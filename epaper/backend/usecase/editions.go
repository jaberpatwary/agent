// Package usecase is what the e-paper does: each day's edition made from
// the English portal's stories and given their full text (editions.go), the
// Star's page plans fetched and kept (plans.go), a local copy taking the
// hosted site's e-paper (mirror.go), and what the pages show (viewer.go).
// It asks the repositories for data and the gateway for the world outside.
// The steps are the hosted site's (Render, main) as they run there.
package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"bangla-news-aggregator/epaper/backend/domain"
	"bangla-news-aggregator/epaper/backend/repository"
)

// StoryWriter gives a story that came in as a brief its full text (the
// English portal's feed reader).
type StoryWriter interface {
	CanRewrite() bool
	FullText(ctx context.Context, a domain.Article) (bool, error)
}

// EnglishEditions makes each day's e-paper from the English portal's
// stories, around the rounds of its feed reader (Before, After).
type EnglishEditions struct {
	editions repository.EditionRepository
	articles repository.ArticleRepository
	writer   StoryWriter
	plans    *Plans
	failed   map[string]bool // e-paper stories whose full text could not be had
	tries    map[string]int  // failed rewrites of an e-paper story
}

// NewEnglishEditions makes the editions from articles, their briefs given
// their full text by writer.
func NewEnglishEditions(editions repository.EditionRepository, articles repository.ArticleRepository, writer StoryWriter, plans *Plans) *EnglishEditions {
	return &EnglishEditions{editions: editions, articles: articles, writer: writer, plans: plans, failed: map[string]bool{}, tries: map[string]int{}}
}

// Before is done before each round of the feed reader.
func (e *EnglishEditions) Before(ctx context.Context) {
	// The Star's page plans of today's paper, once it is out: today's
	// e-paper is set exactly as it.
	e.plans.Ensure(ctx, time.Now().In(domain.Dhaka))
	// Today's e-paper first: made (or remade by newer rules, or on the
	// day's own plans once they come) and its stories given their full
	// text, before new stories take the day's rewrites.
	if err := e.Ensure(time.Now().In(domain.Dhaka)); err != nil {
		log.Printf("[en] e-paper: %v", err)
	}
	fillCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	e.fill(fillCtx, time.Now().In(domain.Dhaka))
	cancel()
}

// After is done after each round: today's edition made again with the new
// stories, should it be thin.
func (e *EnglishEditions) After(context.Context) {
	if err := e.Ensure(time.Now().In(domain.Dhaka)); err != nil {
		log.Printf("[en] e-paper: %v", err)
	}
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

// stories are the stories a day's edition is made from: those published
// the day before, or, for a new portal with less than a day of news, the
// latest ones.
func (e *EnglishEditions) stories(now time.Time) ([]domain.Article, error) {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, domain.Dhaka)
	stories := e.articles.PublishedBetween(midnight.Add(-24*time.Hour), midnight, 200)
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
// had (an outlet that does not let our server read its pages) for others
// of the same page's kind from the same day, whole stories first, never a
// second report of news already printed. It returns how many were swapped.
func (e *EnglishEditions) replace(now time.Time, gone map[string]bool) (int, error) {
	date := now.Format("2006-01-02")
	ed, ok := e.editions.Get(date)
	if !ok {
		return 0, fmt.Errorf("no edition of %s", date)
	}
	var pages []domain.EditionPage
	if err := json.Unmarshal([]byte(ed.Pages), &pages); err != nil {
		return 0, err
	}
	stories, err := e.stories(now)
	if err != nil {
		return 0, err
	}
	swapped := domain.ReplaceIn(pages, stories, e.articles.ByIDs, gone)
	if swapped == 0 {
		return 0, nil
	}
	raw, err := json.Marshal(pages)
	if err != nil {
		return 0, err
	}
	return swapped, e.editions.SetPagesOnly(date, string(raw))
}

// fill gives the stories of today's e-paper their full text. A story that
// came in as a brief (the day's rewrites had run out) is read again at its
// source and rewritten in our words, front page first, so the printed
// pages carry whole stories, not a line or two.
func (e *EnglishEditions) fill(ctx context.Context, now time.Time) {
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
