// Package gateway is the e-paper's door to the world outside: the Star's
// own e-paper (epbeta), for the page plans of each day's paper, and the
// hosted site, whose e-paper a local copy shows.
package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"bangla-news-aggregator/epaper/backend/domain"
)

var tagRe = regexp.MustCompile(`<[^>]+>`)

const epbetaURL = "https://epbeta.thedailystar.net/"

// ErrNotOut: the paper of that day is not all up yet.
var ErrNotOut = errors.New("the paper of that day is not out yet")

// EPBeta asks the Star's e-paper for a day's plans, one request at a time,
// paced.
type EPBeta struct {
	client *http.Client
	base   string
	pause  time.Duration
}

// NewEPBeta is the Star's e-paper (epbeta.thedailystar.net).
func NewEPBeta() *EPBeta {
	return &EPBeta{client: &http.Client{Timeout: 40 * time.Second}, base: epbetaURL, pause: 250 * time.Millisecond}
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

type epEdition struct {
	EditionID   int    `json:"EditionId"`
	DisplayName string `json:"EditionDisplayName"`
}

type epPage struct {
	PageID      int    `json:"PageId"`
	PageNo      string `json:"PageNo"`
	Title       string `json:"NewsProPageTitle"`
	Width       int    `json:"PageWidth"`
	Height      int    `json:"PageHeight"`
	EditionDate string `json:"EditionDate"`
}

type epRect struct {
	ID      int     `json:"ObjectId"`
	Type    int     `json:"ObjectType"`
	Left    float64 `json:"Rect_Left"`
	Top     float64 `json:"Rect_Top"`
	Right   float64 `json:"Rect_Right"`
	Bottom  float64 `json:"Rect_Bottom"`
	Related int     `json:"RelatedStoryID"`
}

type epStory struct {
	Linked  int    `json:"LinkedStoryId"`
	Kicker  string `json:"HeadKicker"`
	Content []struct {
		Headlines []string `json:"Headlines"`
		Body      string   `json:"Body"`
	} `json:"StoryContent"`
}

// FetchDay asks for the editions of a date, their pages, each page's boxes
// and, for each story box, what kind of story the paper set in it.
func (f *EPBeta) FetchDay(ctx context.Context, t time.Time) (domain.PrintDay, error) {
	date := t.Format("02/01/2006")
	var eds []epEdition
	if err := f.get(ctx, http.MethodGet, "Home/GetAllSupplement?edid=1&EditionDate="+date, nil, &eds); err != nil {
		return domain.PrintDay{}, err
	}
	m := domain.MapDay{Date: date}
	det := map[string]domain.Detail{}
	for _, e := range eds {
		if e.EditionID == 0 {
			continue
		}
		var pages []epPage
		if err := f.get(ctx, http.MethodPost, "Home/GetAllpagespost", map[string]any{"editionid": e.EditionID, "editiondate": date}, &pages); err != nil {
			return domain.PrintDay{}, err
		}
		me := domain.MapEd{Name: e.DisplayName}
		_, wanted := domain.EdGroup(e.DisplayName)
		for _, p := range pages {
			if p.PageID == 0 || p.EditionDate != date {
				continue
			}
			var rects []epRect
			if err := f.get(ctx, http.MethodGet, fmt.Sprintf("Home/getingRectangleObject?pageid=%d", p.PageID), nil, &rects); err != nil {
				return domain.PrintDay{}, err
			}
			mp := domain.MapPage{No: p.PageNo, Title: p.Title, W: p.Width, H: p.Height}
			for _, r := range rects {
				mp.Rects = append(mp.Rects, domain.Rect{ID: r.ID, T: r.Type, X1: int(r.Left), Y1: int(r.Top), X2: int(r.Right), Y2: int(r.Bottom), Rel: r.Related})
				if r.Type != 2 || !wanted {
					continue
				}
				var s epStory
				if err := f.get(ctx, http.MethodGet, fmt.Sprintf("Home/getstorydetail?Storyid=%d", r.ID), nil, &s); err != nil {
					continue // the box keeps its plain shape
				}
				det[fmt.Sprint(r.ID)] = storyDetail(s)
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

// storyDetail is what the plan keeps of a story the paper set in a box: how
// many headlines, a kicker, a byline, how much text, whether it is a story's
// rest from another page, and where it goes on.
func storyDetail(s epStory) domain.Detail {
	d := domain.Detail{Linked: s.Linked, Kicker: strings.TrimSpace(s.Kicker)}
	var body strings.Builder
	for _, c := range s.Content {
		for _, h := range c.Headlines {
			if h = strings.TrimSpace(h); h != "" {
				d.Heads = append(d.Heads, h)
			}
		}
		body.WriteString(c.Body)
	}
	b := body.String()
	text := strings.Join(strings.Fields(html.UnescapeString(tagRe.ReplaceAllString(b, " "))), " ")
	d.Byline = strings.Contains(b, "▌")
	d.Chars = len(text)
	d.From = strings.Contains(text, "FROM PAGE") || strings.Contains(text, "From Page")
	d.See = strings.Contains(text, "SEE PAGE")
	return d
}
