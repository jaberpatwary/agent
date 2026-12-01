package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"bangla-news-aggregator/epaper/backend/domain"
	"bangla-news-aggregator/epaper/backend/gateway"
	"bangla-news-aggregator/epaper/backend/repository"
)

// Plans is the Star's page plans, day by day: every night the e-paper takes
// the plans of that day's printed paper from the Star's own e-paper (its
// public page data, no login), only the geometry, and keeps them
// (en_print_plans), so an edition is set exactly as the Star's paper of the
// same date; a day whose paper is not out yet takes the latest paper of the
// same weekday until it is.
type Plans struct {
	repo repository.PlanRepository
	src  *gateway.EPBeta
	last time.Time // the last try, so a paper not out yet is asked again later
	mu   sync.Mutex
}

// NewPlans is the page plans kept in repo, fetched from src.
func NewPlans(repo repository.PlanRepository, src *gateway.EPBeta) *Plans {
	return &Plans{repo: repo, src: src}
}

// Load reads the stored plans.
func (p *Plans) Load() {
	for _, r := range p.repo.All() {
		domain.AddPlan(r)
	}
}

// Ensure fetches and stores the plans of the Star's paper of day t, if not
// known yet, at most every 20 minutes.
func (p *Plans) Ensure(ctx context.Context, t time.Time) {
	date := t.Format("2006-01-02")
	if domain.HasPrintDay(date) {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if time.Since(p.last) < 20*time.Minute {
		return
	}
	p.last = time.Now()
	ctx, cancel := context.WithTimeout(ctx, 8*time.Minute)
	defer cancel()
	d, err := p.src.FetchDay(ctx, t)
	if err != nil {
		log.Printf("[en] the Star's page plans of %s: %v", date, err)
		return
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return
	}
	if err := p.repo.Save(domain.PrintPlan{Date: date, Plan: string(raw)}); err != nil {
		log.Printf("[en] saving the page plans of %s: %v", date, err)
	}
	domain.AddPrintDay(d)
	var s []string
	for _, e := range d.Eds {
		s = append(s, fmt.Sprintf("%s %d pages", e.Name, len(e.Pages)))
	}
	log.Printf("[en] the Star's page plans of %s: %s", date, strings.Join(s, ", "))
}
