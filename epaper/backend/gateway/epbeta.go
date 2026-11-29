package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"bangla-news-aggregator/epaper/backend/domain"
)

// EPBetaURL is The Daily Star's e-paper, whose page plans of each day the
// e-paper is set on.
const EPBetaURL = "https://epbeta.thedailystar.net/"

// ErrNotOut: the paper of that day is not out yet.
var ErrNotOut = errors.New("the paper of that day is not out yet")

// EPBeta asks the Star's e-paper for a day's plans, one request at a time,
// paced.
type EPBeta struct {
	client *http.Client
	base   string
	pause  time.Duration
}

// NewEPBeta is the Star's e-paper at EPBetaURL.
func NewEPBeta() *EPBeta {
	return &EPBeta{client: &http.Client{Timeout: 40 * time.Second}, base: EPBetaURL, pause: 250 * time.Millisecond}
}

func (f *EPBeta) get(ctx context.Context, method, path string, body any, v any) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(f.pause):
	}
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, f.base+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; DailyStarEpaperLayout/1.0)")
	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	res, err := f.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: status %d", path, res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

// FetchDay asks for the editions of a date, their pages, each page's boxes
// and, for each story box, what kind of story the paper set in it.
func (f *EPBeta) FetchDay(ctx context.Context, t time.Time) (domain.PrintDay, error) {
	date := t.Format("02/01/2006")
	var eds []domain.EPEdition
	if err := f.get(ctx, http.MethodGet, "Home/GetAllSupplement?edid=1&EditionDate="+date, nil, &eds); err != nil {
		return domain.PrintDay{}, err
	}
	m := domain.MapDay{Date: date}
	det := map[string]domain.Detail{}
	for _, e := range eds {
		if e.EditionID == 0 {
			continue
		}
		var pages []domain.EPPage
		if err := f.get(ctx, http.MethodPost, "Home/GetAllpagespost", map[string]any{"editionid": e.EditionID, "editiondate": date}, &pages); err != nil {
			return domain.PrintDay{}, err
		}
		me := domain.MapEd{Name: e.DisplayName}
		_, wanted := domain.EdGroup(e.DisplayName)
		for _, p := range pages {
			if p.PageID == 0 || p.EditionDate != date {
				continue
			}
			var rects []domain.EPRect
			if err := f.get(ctx, http.MethodGet, fmt.Sprintf("Home/getingRectangleObject?pageid=%d", p.PageID), nil, &rects); err != nil {
				return domain.PrintDay{}, err
			}
			mp := domain.MapPage{No: p.PageNo, Title: p.Title, W: p.Width, H: p.Height}
			for _, r := range rects {
				mp.Rects = append(mp.Rects, domain.Rect{ID: r.ID, T: r.Type, X1: int(r.Left), Y1: int(r.Top), X2: int(r.Right), Y2: int(r.Bottom), Rel: r.Related})
				if r.Type != 2 || !wanted {
					continue
				}
				var s domain.EPStory
				if err := f.get(ctx, http.MethodGet, fmt.Sprintf("Home/getstorydetail?Storyid=%d", r.ID), nil, &s); err != nil {
					continue // the box keeps its plain shape
				}
				det[fmt.Sprint(r.ID)] = domain.StoryDetail(s)
			}
			me.Pages = append(me.Pages, mp)
		}
		if len(me.Pages) > 0 {
			m.Eds = append(m.Eds, me)
		}
	}
	if !domain.Complete(m) {
		return domain.PrintDay{}, ErrNotOut
	}
	return domain.MakePrintDay(m, det), nil
}
