package english

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Step 2: how much each story counts. The site shows no read counts; its
// home page is its editors' own order of the day's stories (the lead first,
// then the top stories, then each section's), and it lists the Editor's
// Picks. The home page is read every 20 minutes: each story it shows gets a
// weight by its place (the first place 1, lower places less) for each time
// it is shown, so a story long at the top counts most.

// DSRank is how a story of the site stood on its home page.
type DSRank struct {
	URL       string  `gorm:"size:600;primaryKey"`
	Best      int     // its best place on the home page (1 = the first story)
	Seen      int     // how many readings of the home page showed it
	Score     float64 // the weights of its places, summed
	Pick      bool    // in the Editor's Pick list
	FirstSeen time.Time
	LastSeen  time.Time
}

func (DSRank) TableName() string { return "ds_ranks" }

// homeWeight is the weight of a place on the home page: 1 for the first,
// half for the fifth, less below.
func homeWeight(place int) float64 { return 1 / (1 + float64(place-1)/4) }

var storyLink = regexp.MustCompile(`^/[a-z0-9-]+/[a-z0-9/-]*-\d{6,}$`)

// homeOrder is the story links of a home page in its order, and the
// Editor's Picks among them (video pages, which print nothing, left out).
func homeOrder(page string) (order []string, picks map[string]bool, err error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(page))
	if err != nil {
		return nil, nil, err
	}
	picks = map[string]bool{}
	seen := map[string]bool{}
	doc.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		href = strings.TrimSuffix(strings.TrimPrefix(href, dsSite), "/")
		if !storyLink.MatchString(href) || strings.HasPrefix(href, "/star-multimedia/") {
			return
		}
		u := dsSite + href
		if a.Closest(".block-most-popular, .block-most-viewed, .most-popular-layout-2").Length() > 0 {
			picks[u] = true
		}
		if !seen[u] {
			seen[u] = true
			order = append(order, u)
		}
	})
	return order, picks, nil
}

// sampleHome reads the home page once and adds its places to the stories'
// ranks.
func (f *dsFetcher) sampleHome(ctx context.Context) (int, error) {
	body, err := f.get(ctx, f.site+"/")
	if err != nil {
		return 0, err
	}
	order, picks, err := homeOrder(string(body))
	if err != nil || len(order) == 0 {
		return 0, err
	}
	now := time.Now()
	rows := make([]DSRank, 0, len(order))
	for i, u := range order {
		rows = append(rows, DSRank{URL: u, Best: i + 1, Seen: 1, Score: homeWeight(i + 1), Pick: picks[u], FirstSeen: now, LastSeen: now})
	}
	err = f.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "url"}},
		DoUpdates: clause.Assignments(map[string]any{
			"best":      gorm.Expr("LEAST(ds_ranks.best, EXCLUDED.best)"),
			"seen":      gorm.Expr("ds_ranks.seen + 1"),
			"score":     gorm.Expr("ds_ranks.score + EXCLUDED.score"),
			"pick":      gorm.Expr("ds_ranks.pick OR EXCLUDED.pick"),
			"last_seen": gorm.Expr("EXCLUDED.last_seen"),
		}),
	}).Create(&rows).Error
	return len(rows), err
}
