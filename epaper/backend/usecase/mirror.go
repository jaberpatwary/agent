package usecase

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"bangla-news-aggregator/epaper/backend/domain"
	"bangla-news-aggregator/epaper/backend/gateway"
	"bangla-news-aggregator/epaper/backend/repository"
)

// Mirror is a local copy of the portal showing the hosted site's e-paper:
// a copy started with EN_MIRROR=<the hosted site's address> takes the last
// week's editions from it every 20 minutes instead of laying out its own;
// its own templates, styles and scripts draw them. The stories are those
// the e-paper already shows to anyone.
type Mirror struct {
	editions repository.EditionRepository
	articles repository.ArticleRepository
	hosted   *gateway.Hosted
	done     map[string]string // date -> pages already taken, for past days

	mu     sync.RWMutex
	ticker []string // the hosted site's breaking news
}

// NewMirror copies the e-paper of the hosted site at base.
func NewMirror(base string, editions repository.EditionRepository, articles repository.ArticleRepository) *Mirror {
	return &Mirror{editions: editions, articles: articles, hosted: gateway.NewHosted(base), done: map[string]string{}}
}

// Base is the hosted site's address ("" for no copy).
func (m *Mirror) Base() string {
	if m == nil {
		return ""
	}
	return m.hosted.Base()
}

// Ticker is the hosted site's breaking news, by story id (none for no copy).
func (m *Mirror) Ticker() []string {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]string(nil), m.ticker...)
}

// Start copies now (five seconds from now) and every 20 minutes after.
func (m *Mirror) Start() {
	go func() {
		time.Sleep(5 * time.Second)
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			if n, err := m.sync(ctx); err != nil {
				log.Printf("[en] e-paper copy: %v", err)
			} else {
				log.Printf("[en] e-paper copy: %d editions taken from %s", n, m.hosted.Base())
			}
			cancel()
			time.Sleep(20 * time.Minute)
		}
	}()
	log.Printf("[en] the e-paper is copied from %s every 20 minutes", m.hosted.Base())
}

// sync takes the latest edition, every other the hosted site lists and its
// breaking news; an edition of this copy's own among those days goes. A past
// day is taken again only when its pages changed; today's every time, as its
// stories get their full text during the day.
func (m *Mirror) sync(ctx context.Context) (int, error) {
	latest, err := m.hosted.Export(ctx, "")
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
			if err := m.articles.Keep(m.local(a)); err != nil {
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
		m.editions.DropMissing(oldest, latest.Dates)
	}
	for _, d := range latest.Dates {
		if d == latest.Date {
			continue
		}
		if have, ok := m.editions.Get(d); ok && m.done[d] != "" && m.done[d] == have.Pages {
			continue
		}
		ex, err := m.hosted.Export(ctx, d)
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

// take stores an edition, its stories and its page plans as the hosted site
// has them. A story this copy read from the same address under another id
// gives way.
func (m *Mirror) take(ex domain.EdExport) error {
	if ex.Date == "" || len(ex.Pages) == 0 {
		return fmt.Errorf("an empty edition")
	}
	for i := range ex.Articles {
		ex.Articles[i] = m.local(ex.Articles[i])
	}
	pages, err := m.editions.Take(ex)
	if err != nil {
		return err
	}
	m.done[ex.Date] = pages
	for _, p := range ex.Plans {
		domain.AddPlan(p)
	}
	return nil
}

// local is a story as this copy keeps it: a photo the hosted site keeps is
// shown from there.
func (m *Mirror) local(a domain.Article) domain.Article {
	if strings.HasPrefix(a.ImageURL, "/") {
		a.ImageURL = m.hosted.Base() + a.ImageURL
	}
	return a
}
