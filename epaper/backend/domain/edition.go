package domain

import (
	"encoding/json"
	"sort"
	"strings"
	"time"

	endomain "bangla-news-aggregator/english/backend/domain"
)

// edExport is one edition as /epaper/export hands it out.
type EdExport struct {
	Date     string             `json:"date"`
	Layout   int                `json:"layout"`
	Pages    json.RawMessage    `json:"pages"`
	Articles []endomain.Article `json:"articles"`
	Plans    []PrintPlan        `json:"plans"`  // the Star's page plans its pages are set on
	Dates    []string           `json:"dates"`  // the editions there are, newest first
	Ticker   []endomain.Article `json:"ticker"` // the e-paper's breaking news, as the hosted site runs it
}

// planDays are the dates of the Star's papers an edition's pages are set on.
func PlanDays(pages []EditionPage) []string {
	seen := map[string]bool{}
	for _, p := range pages {
		if d, _, ok := strings.Cut(p.Layout, "/"); ok {
			seen[d] = true
		}
	}
	out := make([]string, 0, len(seen))
	for d := range seen {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

// Edition is one day's e-paper: the stories on each page, in order.
type Edition struct {
	Date      string `gorm:"primaryKey;size:10"` // 2006-01-02, Dhaka time
	Pages     string `gorm:"type:text"`          // JSON []EditionPage
	Layout    int    // the layout rules it was made with (editionLayout)
	CreatedAt time.Time
}

func (Edition) TableName() string { return "en_editions" }

// EpaperRead counts how often a story of a day's e-paper was opened, for the
// e-paper's "Most Popular Article" list.
type EpaperRead struct {
	Date      string `gorm:"primaryKey;size:10"`
	ArticleID string `gorm:"primaryKey;size:36"`
	Count     int
}

func (EpaperRead) TableName() string { return "en_epaper_reads" }

// EditionPage is one printed page of an edition.
type EditionPage struct {
	No      int      `json:"no"`
	Name    string   `json:"name"`
	Group   string   `json:"group,omitempty"`  // a supplement (Business, Lifestyle); "" is the Dhaka Edition
	Layout  string   `json:"layout,omitempty"` // the Star's page it is set like (layoutKey)
	Stories []string `json:"stories"`          // article ids, the lead first
	// The Daily Star edition's (dsedition.go): the title its folio prints
	// when it is set like a page of another title, the desk whose stories it
	// prints, a continuation page (the rest of stories begun earlier), a
	// page of a desk's older stories (nothing new that day).
	Title string `json:"title,omitempty"`
	Desk  string `json:"desk,omitempty"`
	Cont  bool   `json:"cont,omitempty"`
	Older bool   `json:"older,omitempty"`
	// Fillers are a desk's older stories, dated, that the continuation pages
	// may print whole after everything of the day, should they have room
	// left (epaper.js prints only those that fit, so no page ends half empty).
	Fillers []string `json:"fillers,omitempty"`
}
