// Package usecase is what the e-paper does: makes its editions (the Daily
// Star edition from the Star's website, or one from the English portal's
// stories, or a copy of the hosted site's), keeps The Daily Star's stories
// and page plans, has the AI editor read the edition, and looks after its
// readers. It asks the repositories for data and the gateway for the world
// outside, never the database or the web itself.
package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"sort"
	"time"

	"epaper/backend/domain"
	"epaper/backend/repository"
)

// ArticleSource is what the e-paper takes from the English portal: its
// stories, read from their table (repository.ArticleRepository).
type ArticleSource interface {
	Latest(n int) []domain.Article
	ByIDs(ids []string) []domain.Article
	Briefs(ids []string) []domain.Article
	PublishedBetween(from, to time.Time, limit int) []domain.Article
	PublishedBefore(t time.Time, limit int) []domain.Article
	Exists(id string) bool
	Keep(a domain.Article) error
}

// StoryWriter gives a story that came in as a brief its full text (a feed
// reader that can rewrite; the e-paper run alone has none).
type StoryWriter interface {
	CanRewrite() bool
	FullText(ctx context.Context, a domain.Article) (bool, error)
}

// EnglishEditions makes the e-paper of each day from the English portal's
// stories (when the copy makes its own: not the Daily Star edition, not a
// copy of the hosted site's), set on the Star's page plans.
type EnglishEditions struct {
	editions repository.EditionRepository // en_editions
	articles ArticleSource
	writer   StoryWriter // nil: the stories are printed as they are
	plans    *Plans
	failed   map[string]bool // stories whose full text could not be had
	tries    map[string]int  // failed rewrites of a story
}

// NewEnglishEditions makes the editions into editions from articles;
// writer may be nil.
func NewEnglishEditions(editions repository.EditionRepository, articles ArticleSource, writer StoryWriter, plans *Plans) *EnglishEditions {
	return &EnglishEditions{editions: editions, articles: articles, writer: writer, plans: plans, failed: map[string]bool{}, tries: map[string]int{}}
}

// Before is done before each round of the English feed reader: today's
// page plans fetched once the paper is out, today's edition made (or made
// again by newer rules, or on the day's own plans) and its stories given
// their full text before new stories take the day's rewrites, the past
// week's editions laid out again when made by older rules.
func (e *EnglishEditions) Before(ctx context.Context) {
	now := time.Now().In(domain.Dhaka)
	e.plans.Ensure(ctx, now)
	if err := e.Ensure(now); err != nil {
		log.Printf("[en] e-paper: %v", err)
	}
	fillCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	e.fill(fillCtx, time.Now().In(domain.Dhaka))
	cancel()
	e.RelayRecent(time.Now().In(domain.Dhaka))
}

// After is done after each round: today's edition made again with the new
// stories, should it be thin.
func (e *EnglishEditions) After(context.Context) {
	if err := e.Ensure(time.Now().In(domain.Dhaka)); err != nil {
		log.Printf("[en] e-paper: %v", err)
	}
}

// Start makes the editions on the e-paper's own clock, now and every 20
// minutes after (the English portal reads its feeds in another program, on
// the same clock): each round is a Before and an After.
func (e *EnglishEditions) Start() {
	go func() {
		time.Sleep(30 * time.Second)
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
			e.Before(ctx)
			e.After(ctx)
			cancel()
			time.Sleep(20 * time.Minute)
		}
	}()
	log.Printf("[en] the e-paper's own edition is made from the English stories every 20 minutes")
}

// Ensure makes today's edition (Dhaka date) if it is missing. It holds the
// stories published the day before; a new portal with less than a day of
// news takes the latest ones instead.
func (e *EnglishEditions) Ensure(now time.Time) error {
	date := now.Format("2006-01-02")
	existing, found := e.editions.Get(date)
	// An edition stands once made, except a thin first one a new portal laid
	// out before it had a day's news, or one made with older layout rules:
	// those are made again.
	// One set on another day's paper is made again once the plans of its own
	// day's paper come (and one set on plans since dropped, again).
	stale := found && (existing.Layout < domain.EditionLayout || domain.HasPrintDay(date) != domain.OnOwnPlans(existing))
	if found && !stale && domain.StoriesIn(existing) >= domain.FullEditionStories {
		return nil
	}
	stories, err := e.stories(now)
	if err != nil {
		return err
	}
	pages := domain.LayoutEdition(stories, now)
	raw, err := json.Marshal(pages)
	if err != nil {
		return err
	}
	if found {
		if !stale && len(stories) <= domain.StoriesIn(existing) {
			return nil
		}
		return e.editions.SetPages(date, string(raw), domain.EditionLayout)
	}
	return e.editions.Create(domain.Edition{Date: date, Pages: string(raw), Layout: domain.EditionLayout})
}

// RelayRecent lays out again the editions of the week before today that
// were made with older layout rules, so the recent papers in the date list
// have no gaps either. Only editions that exist are touched.
func (e *EnglishEditions) RelayRecent(now time.Time) {
	n := 0
	for i := 1; i <= 6; i++ {
		d := now.AddDate(0, 0, -i)
		day := time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, domain.Dhaka)
		ed, ok := e.editions.OlderLayout(day.Format("2006-01-02"), domain.EditionLayout)
		if !ok {
			continue
		}
		if err := e.Ensure(day); err != nil {
			log.Printf("[en] e-paper %s: %v", ed.Date, err)
			continue
		}
		n++
	}
	if n > 0 {
		log.Printf("[en] e-paper: %d editions of the past week laid out again by the newer rules", n)
	}
}

// stories are the stories a day's edition is made from: those published
// the day before, or, for a new portal with less than a day of news, the
// latest ones.
func (e *EnglishEditions) stories(now time.Time) ([]domain.Article, error) {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, domain.Dhaka)
	// Up to 400: the pages short of text take the day's news beyond their
	// places, so that no page is left with gaps.
	stories := e.articles.PublishedBetween(midnight.Add(-24*time.Hour), midnight, 400)
	if len(stories) >= domain.MinEditionStories {
		return stories, nil
	}
	stories = e.articles.PublishedBefore(now, 80)
	if len(stories) < domain.FirstEditionStories {
		return nil, errors.New("not enough stories for a first edition yet")
	}
	return stories, nil
}

// replace swaps the stories of today's edition whose full text cannot be
// had (an outlet that does not let our server read its pages) for others of
// the same page's kind from the same day, whole stories first, never a
// second report of news already printed. It returns how many were swapped.
func (e *EnglishEditions) replace(now time.Time, gone map[string]bool) (int, error) {
	date := now.Format("2006-01-02")
	ed, ok := e.editions.Get(date)
	if !ok {
		return 0, errors.New("no edition of " + date)
	}
	var pages []domain.EditionPage
	if err := json.Unmarshal([]byte(ed.Pages), &pages); err != nil {
		return 0, err
	}
	stories, err := e.stories(now)
	if err != nil {
		return 0, err
	}
	var ids []string
	in := map[string]bool{}
	for _, p := range pages {
		for _, id := range p.Stories {
			in[id] = true
			ids = append(ids, id)
		}
	}
	var heads []map[string]bool
	for _, a := range e.articles.ByIDs(ids) {
		if !gone[a.ID.String()] {
			heads = append(heads, domain.HeadWords(a.Title))
		}
	}
	cands := domain.DropRepeats(stories)
	sort.SliceStable(cands, func(i, j int) bool { return domain.PrintWeight(cands[i]) > domain.PrintWeight(cands[j]) })
	swapped := 0
	for pi := range pages {
		plan, planned := domain.PlanFor(pages[pi].Group, pages[pi].Name)
		for si, id := range pages[pi].Stories {
			if !gone[id] {
				continue
			}
			for _, c := range cands {
				cid := c.ID.String()
				if in[cid] || gone[cid] || (planned && !plan.Match(c)) || domain.Repeats(c, heads) {
					continue
				}
				pages[pi].Stories[si] = cid
				in[cid] = true
				heads = append(heads, domain.HeadWords(c.Title))
				swapped++
				break
			}
		}
	}
	if swapped == 0 {
		return 0, nil
	}
	raw, err := json.Marshal(pages)
	if err != nil {
		return 0, err
	}
	return swapped, e.editions.SetPagesOnly(date, string(raw))
}

// fill gives the stories of today's edition their full text. A story that
// came in as a brief (the day's rewrites had run out) is read again at its
// source and rewritten in our words, front page first, so the printed pages
// carry whole stories, not a line or two.
func (e *EnglishEditions) fill(ctx context.Context, now time.Time) {
	if e.writer == nil {
		return
	}
	// A story whose full text cannot be had is swapped for another of its
	// page's kind, which the next round fills.
	for round := 0; round < 4 && ctx.Err() == nil; round++ {
		if !e.fillRound(ctx, now) {
			return
		}
		n, err := e.replace(now, e.failed)
		if err != nil {
			log.Printf("[en] e-paper: %v", err)
		}
		if n == 0 {
			return
		}
		log.Printf("[en] e-paper %s: %d stories without their full text swapped for others", now.Format("2006-01-02"), n)
	}
}

// fillRound rewrites the edition's briefs once; it reports whether any
// story failed (and so could be swapped).
func (e *EnglishEditions) fillRound(ctx context.Context, now time.Time) bool {
	date := now.Format("2006-01-02")
	ed, pages, err := e.editions.For(date)
	if err != nil || ed.Date != date {
		return false
	}
	var ids []string
	for _, p := range pages {
		ids = append(ids, p.Stories...)
	}
	byID := map[string]domain.Article{}
	for _, a := range e.articles.Briefs(ids) {
		byID[a.ID.String()] = a
	}
	done, failed, aiErrors := 0, false, 0
	for _, id := range ids {
		a, ok := byID[id]
		if !ok || e.failed[id] {
			continue
		}
		if ctx.Err() != nil || !e.writer.CanRewrite() {
			break
		}
		read, err := e.writer.FullText(ctx, a)
		if !read {
			e.failed[id] = true // the outlet's page could not be read
			failed = true
			continue
		}
		if err != nil {
			log.Printf("[en] e-paper rewrite %q: %v", a.Title, err)
			if aiErrors++; aiErrors >= 3 {
				break // the AI is out of quota or down: try again next run
			}
			if e.tries[id]++; e.tries[id] >= 2 {
				e.failed[id] = true
				failed = true
			}
			continue
		}
		aiErrors = 0
		done++
	}
	if done > 0 {
		log.Printf("[en] e-paper %s: %d stories given their full text", date, done)
	}
	return failed
}
