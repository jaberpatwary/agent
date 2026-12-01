package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"regexp"
	"strings"
	"time"

	"bangla-news-aggregator/english/backend/domain"
	"bangla-news-aggregator/english/backend/repository"
	"bangla-news-aggregator/shared/ai"
	"bangla-news-aggregator/shared/imagestore"
	"bangla-news-aggregator/shared/rss"
)

// Source is one English outlet's feed. Addresses with "sitemap" are read as
// news sitemaps.
type Source struct{ Name, Feed string }

// sources are Bangladesh's English-language outlets that publish a feed the
// portal may read. Daily Sun, Jagonews24 English and bdnews24 answer bots
// with a block page and are left out; UNB, The Independent, Bangladesh Post
// and Dhaka Post English publish no feed; The Financial Express and BSS list
// only their section pages.
var sources = []Source{
	{"The Daily Star", "https://www.thedailystar.net/frontpage/rss.xml"},
	{"The Daily Star", "https://www.thedailystar.net/rss.xml"},
	{"The Daily Star", "https://www.thedailystar.net/news/bangladesh/rss.xml"},
	{"The Daily Star", "https://www.thedailystar.net/news/politics/rss.xml"},
	{"The Daily Star", "https://www.thedailystar.net/news/crime-justice/rss.xml"},
	{"The Daily Star", "https://www.thedailystar.net/news/accidents-and-fires/rss.xml"},
	{"The Daily Star", "https://www.thedailystar.net/news/world/rss.xml"},
	{"The Daily Star", "https://www.thedailystar.net/business/rss.xml"},
	{"The Daily Star", "https://www.thedailystar.net/sports/rss.xml"},
	{"The Daily Star", "https://www.thedailystar.net/opinion/rss.xml"},
	{"The Daily Star", "https://www.thedailystar.net/opinion/editorial/rss.xml"},
	{"The Daily Star", "https://www.thedailystar.net/life-living/rss.xml"},
	{"The Daily Star", "https://www.thedailystar.net/entertainment/rss.xml"},
	{"The Daily Star", "https://www.thedailystar.net/culture/rss.xml"},
	{"The Daily Star", "https://www.thedailystar.net/tech-startup/rss.xml"},
	{"The Daily Star", "https://www.thedailystar.net/environment/rss.xml"},
	{"The Daily Star", "https://www.thedailystar.net/health/rss.xml"},
	{"The Daily Star", "https://www.thedailystar.net/youth/rss.xml"},
	{"Dhaka Tribune", "https://www.dhakatribune.com/feed/"},
	{"Prothom Alo English", "https://en.prothomalo.com/feed/"},
	{"Prothom Alo English", "https://en.prothomalo.com/stories.rss"},
	{"The Business Standard", "https://www.tbsnews.net/top-news/rss.xml"},
	{"Daily Observer", "https://www.observerbd.com/rss.php"},
	{"New Age", "https://www.newagebd.net/news-sitemap/1.xml"},
}

const (
	perRunNew       = 40 // new stories looked at per run
	perSourcePerRun = 5  // per feed, so one busy feed cannot fill the page
	maxAge          = 96 * time.Hour
)

// Ingest reads the English outlets' feeds every 20 minutes into the
// portal: each new story's full text read at its source, its photo, its
// section, and the text rewritten in our words by the AI while the day's
// rewrites last (else a brief that links to the source).
type Ingest struct {
	repo     repository.ArticleRepository
	rss      *rss.Client
	images   *imagestore.Store // nil: photos are shown from their outlets
	ai       *ai.Gateway
	rewrites int // a day's cap on AI rewrites

	// Before and After are done around each round of reading (the e-paper
	// makes its edition from the stories there; nil: nothing).
	Before, After func(ctx context.Context)
}

// NewIngest is the feed reader: rewrites is the day's cap on AI rewrites;
// images may be nil.
func NewIngest(repo repository.ArticleRepository, feeds *rss.Client, images *imagestore.Store, gw *ai.Gateway, rewrites int) *Ingest {
	return &Ingest{repo: repo, rss: feeds, images: images, ai: gw, rewrites: rewrites}
}

// run reads every feed once and stores the new stories.
func (w *Ingest) run(ctx context.Context) {
	var found []rss.Item
	names := map[string]string{}
	feeds := map[string]string{}
	for _, src := range sources {
		items, err := w.rss.Fetch(ctx, src.Feed)
		if err != nil {
			log.Printf("[en] %s: %v", src.Name, err)
			continue
		}
		n := 0
		for _, it := range items {
			if it.Link == "" || n >= perSourcePerRun*3 {
				continue
			}
			if !it.Published.IsZero() && time.Since(it.Published) > maxAge {
				continue
			}
			names[it.Link] = src.Name
			feeds[it.Link] = src.Feed
			found = append(found, it)
			n++
		}
	}
	links := make([]string, 0, len(found))
	for _, it := range found {
		links = append(links, it.Link)
	}
	seen := w.seen(links)

	perSource := map[string]int{}
	added := 0
	for _, it := range found {
		if added >= perRunNew || ctx.Err() != nil {
			break
		}
		name, feed := names[it.Link], feeds[it.Link]
		if seen[it.Link] || perSource[feed] >= perSourcePerRun {
			continue
		}
		seen[it.Link] = true
		w.repo.MarkSeen(it.Link)
		if w.repeated(plain(it.Title)) {
			continue // the same story under another address
		}
		if a, ok := w.build(ctx, it, name); ok {
			if err := w.repo.Create(&a); err == nil {
				perSource[feed]++
				added++
			}
		}
	}
	if added > 0 {
		log.Printf("[en] added %d stories", added)
	}
}

// repeated reports a headline already stored in the last three days.
func (w *Ingest) repeated(title string) bool {
	return title != "" && w.repo.TitleSince(title, time.Now().Add(-72*time.Hour))
}

// seen is the addresses already looked at, or already stored.
func (w *Ingest) seen(links []string) map[string]bool { return w.repo.Seen(links) }

var tagRe = regexp.MustCompile(`<[^>]+>`)

func plain(s string) string {
	s = tagRe.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(html.UnescapeString(s)), " ")
}

// build turns a feed entry into a story: the full text from its page, its
// photo kept on our side, and the text rewritten in our words when the AI
// allows; otherwise a brief that links to the source.
func (w *Ingest) build(ctx context.Context, it rss.Item, source string) (domain.Article, bool) {
	resolved, image, body := w.rss.Enrich(ctx, it.Link)
	if resolved == "" {
		resolved = it.Link
	}
	if image == "" {
		image = it.ImageURL
	}
	if image == "" || domain.PlaceholderImage(image) {
		return domain.Article{}, false // The Daily Star shows every story with a photo
	}
	if w.images != nil {
		if local, err := w.images.Fetch(ctx, image); err == nil {
			image = local
		} else {
			return domain.Article{}, false
		}
	}
	title := strings.TrimSpace(plain(it.Title))
	if title == "" || domain.Advertorial(title) {
		return domain.Article{}, false
	}
	text := plain(body)
	fed := strings.TrimSuffix(plain(it.Content), " Details") // Dhaka Tribune's "Details" link
	if len(text) < 400 && len(fed) > len(text) {
		text = fed // the page could not be read, but the feed carries the story
	}
	summary := fed
	if summary == "" || len(summary) > 400 {
		summary = firstSentences(text, 260)
	}
	published := it.Published
	if published.IsZero() || published.After(time.Now()) {
		published = time.Now()
	}
	section, sub := domain.Classify(resolved, title)
	a := domain.Article{
		Title: title, Summary: summary, ImageURL: image, SourceName: source, SourceURL: it.Link,
		Section: section, Sub: sub, PublishedAt: published,
	}
	if len(text) > 400 && w.CanRewrite() {
		if head, intro, paras, err := w.rewrite(ctx, title, text); err == nil {
			now := time.Now()
			a.Title, a.Content, a.Rewritten, a.RewrittenAt = head, paras, true, &now
			if intro != "" {
				a.Summary = intro
			}
		} else {
			log.Printf("[en] rewrite %q: %v", title, err)
		}
	}
	return a, true
}

func firstSentences(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := s[:max]
	if i := strings.LastIndex(cut, ". "); i > 80 {
		return cut[:i+1]
	}
	if i := strings.LastIndex(cut, " "); i > 0 {
		return cut[:i] + "…"
	}
	return cut
}

// CanRewrite tells the day's AI rewrites are not used up.
func (w *Ingest) CanRewrite() bool {
	if w.ai == nil || w.rewrites <= 0 {
		return false
	}
	return w.repo.RewrittenSince(time.Now().Add(-24*time.Hour)) < int64(w.rewrites)
}

// reclassify moves stories an older rule put in the wrong section: headlines
// taken for sports or business by a single word ("Awami League" for
// football, "protest" for a cricket Test).
func (w *Ingest) reclassify() {
	moved := 0
	for _, a := range w.repo.SportsAndBusiness() {
		if s, _ := domain.PlaceByPath(a.SourceURL); s != "" {
			continue // placed by its address, which no rule change touches
		}
		section, sub := domain.Classify(a.SourceURL, a.Title)
		if section != a.Section {
			if w.repo.SetSection(a.ID, section, sub) == nil {
				moved++
			}
		}
	}
	if moved > 0 {
		log.Printf("[en] %d stories moved to their right section", moved)
	}
}

const rewriteSystem = `You are a sub-editor at an English-language daily in Dhaka. Rewrite the news story you are given for our readers, in your own words.
Rules:
- Keep every fact, name, number, date, place and the attribution of every quote exactly as given. Add nothing that is not in the text.
- Do not copy sentences from the original; restructure and rephrase. Short quotes may be kept in quotation marks with their speaker.
- Neutral news style in the British English used by Bangladeshi newspapers. Lead with the most important fact.
- Never mention the outlet the story came from.
Return only JSON: {"headline": "...", "intro": "one sentence summing the story up", "paragraphs": ["...", "..."]}`

func (w *Ingest) rewrite(ctx context.Context, title, text string) (head, intro, paras string, err error) {
	if len(text) > 7000 {
		text = text[:7000]
	}
	res, _ := w.ai.Run(ctx, ai.GatewayRequest{
		Task: "rewrite", System: rewriteSystem, JSON: true, MaxTokens: 3000,
		User: "Headline: " + title + "\n\nStory:\n" + text,
	})
	if res.Err != nil {
		return "", "", "", res.Err
	}
	raw := strings.TrimSpace(res.Text)
	if i := strings.Index(raw, "{"); i >= 0 {
		raw = raw[i:]
	}
	if i := strings.LastIndex(raw, "}"); i >= 0 {
		raw = raw[:i+1]
	}
	var out struct {
		Headline   string   `json:"headline"`
		Intro      string   `json:"intro"`
		Paragraphs []string `json:"paragraphs"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return "", "", "", fmt.Errorf("bad JSON from %s: %w", res.Provider, err)
	}
	if strings.TrimSpace(out.Headline) == "" || len(out.Paragraphs) < 2 {
		return "", "", "", fmt.Errorf("incomplete rewrite from %s", res.Provider)
	}
	var b strings.Builder
	for _, p := range out.Paragraphs {
		// (A model that escapes its quotes twice leaves \" in the text.)
		if p = strings.TrimSpace(domain.Unslash(p)); p != "" {
			b.WriteString("<p>" + html.EscapeString(p) + "</p>\n")
		}
	}
	return strings.TrimSpace(domain.Unslash(out.Headline)), strings.TrimSpace(domain.Unslash(out.Intro)), b.String(), nil
}

// FullText reads a story again at its source and rewrites it in our words:
// an e-paper story that came in as a brief, when the day's rewrites had run
// out. It reports false when the source page could not be read, and the
// AI's error when the rewrite failed.
func (w *Ingest) FullText(ctx context.Context, a domain.Article) (bool, error) {
	_, _, body := w.rss.Enrich(ctx, a.SourceURL)
	text := plain(body)
	if len(text) < 400 {
		return false, nil // the outlet's page could not be read
	}
	head, intro, paras, err := w.rewrite(ctx, a.Title, text)
	if err != nil {
		return true, err
	}
	return true, w.repo.SetRewrite(a.ID, head, paras, intro)
}

// Start reads the feeds every 20 minutes (the first time 45 seconds from
// now), with Before and After done around each round, until ctx ends.
func (w *Ingest) Start(ctx context.Context) {
	go func() {
		tick := time.NewTicker(20 * time.Minute)
		defer tick.Stop()
		select {
		case <-ctx.Done():
			return
		case <-time.After(45 * time.Second):
		}
		w.reclassify()
		for {
			if w.Before != nil {
				w.Before(ctx)
			}
			runCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
			w.run(runCtx)
			cancel()
			if w.After != nil {
				w.After(ctx)
			}
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
}
