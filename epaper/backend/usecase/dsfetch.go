package usecase

import (
	"context"
	"log"
	"sort"
	"sync"
	"time"

	"bangla-news-aggregator/epaper/backend/domain"
	"bangla-news-aggregator/epaper/backend/gateway"
	"bangla-news-aggregator/epaper/backend/repository"
)

// DSFetcher keeps The Daily Star's stories as its website has them: the new
// ones of its sitemap every 20 minutes, its home page's order, each desk's
// latest from its section pages when a desk is short, and stories read
// again when the rules of reading change or before an edition is made.
type DSFetcher struct {
	repo   repository.DSStoryRepository
	web    *gateway.DSWeb
	pause  time.Duration
	filled map[string]time.Time // when each desk's section pages were last read (backfill)
	mu     sync.Mutex           // one reading of the site at a time
}

// NewDSFetcher reads web into repo.
func NewDSFetcher(repo repository.DSStoryRepository, web *gateway.DSWeb) *DSFetcher {
	return &DSFetcher{repo: repo, web: web, pause: 1500 * time.Millisecond, filled: map[string]time.Time{}}
}

// Start reads the site now and every 20 minutes after: its home page's
// order, then the new stories.
func (f *DSFetcher) Start() {
	go func() {
		time.Sleep(20 * time.Second)
		f.reDesk()
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 18*time.Minute)
			if _, err := f.sampleHome(ctx); err != nil {
				log.Printf("[ds] home page: %v", err)
			}
			f.ReadNew(ctx)
			if n, err := f.backfill(ctx, 6); err != nil {
				log.Printf("[ds] desks' latest stories: %v (%d read)", err, n)
			} else if n > 0 {
				log.Printf("[ds] desks' latest stories: %d read from their section pages", n)
			}
			if n, err := f.rereadOld(ctx, 150); n > 0 || err != nil {
				log.Printf("[ds] %d stories read again by the newer rules (%v)", n, err)
			}
			cancel()
			time.Sleep(20 * time.Minute)
		}
	}()
	log.Printf("[ds] The Daily Star's stories are read from %s every 20 minutes", domain.DSSitemap)
}

// ReadNew reads the stories the sitemap lists that are not kept yet.
func (f *DSFetcher) ReadNew(ctx context.Context) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if n, err := f.run(ctx); err != nil {
		log.Printf("[ds] The Daily Star: %v (%d new stories read)", err, n)
	} else if n > 0 {
		log.Printf("[ds] The Daily Star: %d new stories read", n)
	}
}

// wait pauses between two pages of the site; false when ctx ends.
func (f *DSFetcher) wait(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(f.pause):
		return true
	}
}

// run reads the stories the sitemap lists that are not kept yet, oldest
// first, and returns how many it kept.
func (f *DSFetcher) run(ctx context.Context) (int, error) {
	entries, err := f.web.Sitemap(ctx)
	if err != nil {
		return 0, err
	}
	urls := make([]string, len(entries))
	for i, e := range entries {
		urls[i] = e.URL
	}
	known := f.repo.KnownURLs(urls)
	sort.Slice(entries, func(i, j int) bool { return entries[i].Published.Before(entries[j].Published) })
	n := 0
	for _, e := range entries {
		if known[e.URL] {
			continue
		}
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		s, err := f.web.Story(ctx, e)
		if err != nil {
			log.Printf("[ds] %s: %v", e.URL, err)
		} else if err := f.repo.Create(&s); err != nil {
			log.Printf("[ds] %s: %v", e.URL, err)
		} else {
			n++
		}
		if !f.wait(ctx) {
			return n, ctx.Err()
		}
	}
	return n, nil
}

// Refresh reads again the stories published since the given time, so the
// edition prints them as the site has them last (a story is often added to
// during the day).
func (f *DSFetcher) Refresh(ctx context.Context, since time.Time) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, old := range f.repo.Since(since) {
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		s, err := f.web.Story(ctx, gateway.DSEntry{URL: old.URL, Title: old.Title, Published: old.PublishedAt})
		if err == nil && s.Chars > 0 {
			s.ID, s.CreatedAt = old.ID, old.CreatedAt
			domain.KeepEditor(&s, old)
			if f.repo.Save(&s) == nil {
				n++
			}
		}
		if !f.wait(ctx) {
			return n, ctx.Err()
		}
	}
	return n, nil
}

// backfill reads, for each desk with fewer than want stories of the last
// week, its section pages and the latest stories listed there that are not
// kept yet; each desk at most once in six hours.
func (f *DSFetcher) backfill(ctx context.Context, want int) (int, error) {
	n := 0
	desks := make([]string, 0, len(domain.DSDeskPages))
	for d := range domain.DSDeskPages {
		desks = append(desks, d)
	}
	sort.Strings(desks)
	for _, desk := range desks {
		if time.Since(f.filled[desk]) < 6*time.Hour {
			continue
		}
		have := f.repo.CountDesk(desk, time.Now().AddDate(0, 0, -7))
		if have >= want {
			continue
		}
		f.filled[desk] = time.Now()
		var links []string
		seen := map[string]bool{}
		for _, page := range domain.DSDeskPages[desk] {
			list, err := f.web.SectionLinks(ctx, page)
			if err != nil {
				log.Printf("[ds] %s: %v", page, err)
				continue
			}
			for _, u := range list {
				if d, _ := domain.DeskOf(gateway.SectionPath(u), "", "", ""); d == desk && !seen[u] {
					seen[u] = true
					links = append(links, u)
				}
			}
			if !f.wait(ctx) {
				return n, ctx.Err()
			}
		}
		got := f.repo.KnownURLs(links)
		took := 0
		for _, u := range links {
			if took >= want-have {
				break
			}
			if got[u] {
				continue
			}
			s, err := f.web.Story(ctx, gateway.DSEntry{URL: u})
			if err == nil {
				err = f.repo.Create(&s)
			}
			if err != nil {
				log.Printf("[ds] %s: %v", u, err)
			} else {
				n++
				took++
			}
			if !f.wait(ctx) {
				return n, ctx.Err()
			}
		}
	}
	return n, nil
}

// rereadOld reads again, the latest first, up to n stories read by older
// rules. A page that cannot be read now keeps the text it has. (One story
// at a time holds the reading: the midnight edition does not wait for all.)
func (f *DSFetcher) rereadOld(ctx context.Context, n int) (int, error) {
	done := 0
	for _, old := range f.repo.ReadByOlderRules(gateway.DSReadRules, n) {
		if ctx.Err() != nil {
			return done, ctx.Err()
		}
		f.mu.Lock()
		s, err := f.web.Story(ctx, gateway.DSEntry{URL: old.URL, Title: old.Title, Published: old.PublishedAt})
		if err != nil || (s.Chars == 0 && old.Chars > 0) {
			f.repo.SetRules(old.ID, gateway.DSReadRules)
		} else {
			s.ID, s.CreatedAt = old.ID, old.CreatedAt
			domain.KeepEditor(&s, old)
			if f.repo.Save(&s) == nil {
				done++
			}
		}
		f.mu.Unlock()
		if !f.wait(ctx) {
			return done, ctx.Err()
		}
	}
	return done, nil
}

// sampleHome reads the home page once and adds its places to the stories'
// ranks.
func (f *DSFetcher) sampleHome(ctx context.Context) (int, error) {
	order, picks, err := f.web.Home(ctx)
	if err != nil || len(order) == 0 {
		return 0, err
	}
	now := time.Now()
	rows := make([]domain.DSRank, 0, len(order))
	for i, u := range order {
		rows = append(rows, domain.DSRank{URL: u, Best: i + 1, Seen: 1, Score: domain.HomeWeight(i + 1), Pick: picks[u], FirstSeen: now, LastSeen: now})
	}
	return len(rows), f.repo.AddHomeSample(rows)
}

// reDesk sets again, by the rules of the desks, the desk of every story, so
// stories read before a rule changed follow it too.
func (f *DSFetcher) reDesk() {
	for _, s := range f.repo.ForDesks() {
		if s.DeskAI != "" { // the AI editor's desk stands
			continue
		}
		if d, sure := domain.DeskOf(s.Path, s.Byline, s.Title, s.Lede); d != s.Desk || sure != s.DeskSure {
			f.repo.SetDesk(s.ID, d, sure)
		}
	}
}
