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

// Plans keeps The Daily Star's page plans of each day: those stored, and a
// day's own once its paper is out (read from epbeta), which the editions
// are then set on.
type Plans struct {
	repo repository.PlanRepository
	src  *gateway.EPBeta
	last time.Time // the last try, so a paper not out yet is asked again later
	mu   sync.Mutex
}

// NewPlans is the page plans kept in repo, read from src (nil: none read).
func NewPlans(repo repository.PlanRepository, src *gateway.EPBeta) *Plans {
	return &Plans{repo: repo, src: src}
}

// Load takes the stored plans into the layout's plans.
func (p *Plans) Load() {
	for _, r := range p.repo.All() {
		var d domain.PrintDay
		if json.Unmarshal([]byte(r.Plan), &d) == nil && len(d.Eds) > 0 {
			domain.AddPrintDay(d)
		}
	}
}

// Ensure fetches and stores the plans of the Star's paper of day t, if not
// known yet, at most every 20 minutes.
func (p *Plans) Ensure(ctx context.Context, t time.Time) {
	date := t.Format("2006-01-02")
	if p.src == nil || domain.HasPrintDay(date) {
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

// Take adds plans another copy of the e-paper has (the mirror).
func (p *Plans) Take(plans []domain.PrintPlan) error {
	for _, x := range plans {
		if err := p.repo.Save(x); err != nil {
			return err
		}
	}
	for _, x := range plans {
		var d domain.PrintDay
		if json.Unmarshal([]byte(x.Plan), &d) == nil && len(d.Eds) > 0 {
			domain.AddPrintDay(d)
		}
	}
	return nil
}
