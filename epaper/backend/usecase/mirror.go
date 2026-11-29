package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	endomain "bangla-news-aggregator/english/backend/domain"
	"bangla-news-aggregator/epaper/backend/domain"
	"bangla-news-aggregator/epaper/backend/repository"
)

// Mirror copies the hosted site's editions (with their stories and page
// plans) and its breaking news into this copy, every 20 minutes (EN_MIRROR).
type Mirror struct {
	editions repository.EditionRepository // en_editions
	articles ArticleSource
	plans    *Plans
	base     string
	client   *http.Client
	done     map[string]string // date -> pages already taken, for past days

	mu     sync.RWMutex
	ticker []string // the hosted site's breaking news
}

// NewMirror copies the site at base into editions, articles and plans.
func NewMirror(base string, editions repository.EditionRepository, articles ArticleSource, plans *Plans) *Mirror {
	return &Mirror{editions: editions, articles: articles, plans: plans, base: strings.TrimRight(base, "/"),
		client: &http.Client{Timeout: 90 * time.Second}, done: map[string]string{}}
}

// Base is the hosted site copied (for its "Most Popular Article").
func (m *Mirror) Base() string {
	if m == nil {
		return ""
	}
	return m.base
}

// Ticker is the ids of the hosted site's breaking news, as last copied.
func (m *Mirror) Ticker() []string {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]string(nil), m.ticker...)
}

// Start copies now and every 20 minutes after.
func (m *Mirror) Start() {
	go func() {
		time.Sleep(5 * time.Second)
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			if n, err := m.sync(ctx); err != nil {
				log.Printf("[en] e-paper copy: %v", err)
			} else {
				log.Printf("[en] e-paper copy: %d editions taken from %s", n, m.base)
			}
			cancel()
			time.Sleep(20 * time.Minute)
		}
	}()
	log.Printf("[en] the e-paper is copied from %s every 20 minutes", m.base)
}

// sync takes the latest edition, every other the hosted site lists and its
// breaking news; an edition of this copy's own among those days goes. A past
// day is taken again only when its pages changed; today's every time, as its
// stories get their full text during the day.
func (m *Mirror) sync(ctx context.Context) (int, error) {
	latest, err := m.fetch(ctx, "")
	if err != nil {
		return 0, err
	}
	n := 0
	if err := m.take(latest); err != nil {
		return n, err
	}
	n++
	if len(latest.Ticker) > 0 {
		ids := make([]string, 0, len(latest.Ticker))
		for _, a := range latest.Ticker {
			if err := m.store(a); err != nil {
				return n, err
			}
			ids = append(ids, a.ID.String())
		}
		m.mu.Lock()
		m.ticker = ids
		m.mu.Unlock()
	}
	if len(latest.Dates) > 0 {
		oldest := latest.Dates[len(latest.Dates)-1]
		if err := m.editions.DropMissing(oldest, latest.Dates); err != nil {
			return n, err
		}
	}
	for _, d := range latest.Dates {
		if d == latest.Date {
			continue
		}
		if have, ok := m.editions.Get(d); ok && m.done[d] != "" && m.done[d] == have.Pages {
			continue
		}
		ex, err := m.fetch(ctx, d)
		if err != nil {
			return n, err
		}
		if err := m.take(ex); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func (m *Mirror) fetch(ctx context.Context, date string) (domain.EdExport, error) {
	var ex domain.EdExport
	u := m.base + "/epaper/export"
	if date != "" {
		u += "?date=" + url.QueryEscape(date)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return ex, err
	}
	res, err := m.client.Do(req)
	if err != nil {
		return ex, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return ex, fmt.Errorf("%s: %s", u, res.Status)
	}
	return ex, json.NewDecoder(res.Body).Decode(&ex)
}

// take stores an edition, its stories and its page plans as the hosted site
// has them. A story this copy read from the same address under another id
// gives way.
func (m *Mirror) take(ex domain.EdExport) error {
	if ex.Date == "" || len(ex.Pages) == 0 {
		return fmt.Errorf("an empty edition")
	}
	for _, a := range ex.Articles {
		if err := m.store(a); err != nil {
			return err
		}
	}
	if err := m.plans.Take(ex.Plans); err != nil {
		return err
	}
	ed := domain.Edition{Date: ex.Date, Pages: string(ex.Pages), Layout: ex.Layout, CreatedAt: time.Now()}
	if err := m.editions.Upsert(ed); err != nil {
		return err
	}
	m.done[ex.Date] = ed.Pages
	return nil
}

// store keeps a story as the hosted site has it.
func (m *Mirror) store(a endomain.Article) error {
	if strings.HasPrefix(a.ImageURL, "/") { // a photo the hosted site keeps
		a.ImageURL = m.base + a.ImageURL
	}
	return m.articles.Keep(a)
}
