package usecase

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	endomain "bangla-news-aggregator/english/backend/domain"
	"bangla-news-aggregator/epaper/backend/domain"
	"bangla-news-aggregator/epaper/backend/repository"
)

// ErrNoStory: no story has that id.
var ErrNoStory = errors.New("no such story")

// Viewer is what the e-paper's pages show: an edition's pages drawn with
// their stories, the dates there are, the stories read most, the breaking
// news, an edition handed to a copy.
type Viewer struct {
	editions repository.EditionRepository
	articles repository.ArticleRepository
	reads    repository.ReadRepository
	plans    repository.PlanRepository
	mirror   *Mirror // nil: not a copy of the hosted site
}

// NewViewer is the e-paper's pages over these sources; mirror may be nil.
func NewViewer(editions repository.EditionRepository, articles repository.ArticleRepository, reads repository.ReadRepository, plans repository.PlanRepository, mirror *Mirror) *Viewer {
	return &Viewer{editions: editions, articles: articles, reads: reads, plans: plans, mirror: mirror}
}

// For is the edition of a day, or the latest before it ("": the latest).
func (v *Viewer) For(date string) (domain.Edition, []domain.EditionPage, error) {
	return v.editions.For(date)
}

// Dates is the days there are editions of, the latest first.
func (v *Viewer) Dates(n int) []string { return v.editions.Dates(n) }

// Draw draws an edition's pages with every story on every page, for the
// page drawings and the pop-ups.
func (v *Viewer) Draw(date string, pages []domain.EditionPage) ([]domain.DrawnPage, []domain.PageGroup, int) {
	var ids []string
	for _, p := range pages {
		ids = append(ids, p.Stories...)
	}
	byID := map[string]domain.Article{}
	for _, a := range v.articles.ByIDs(ids) {
		if endomain.PlaceholderImage(a.ImageURL) { // an outlet's "no image" picture
			a.ImageURL = ""
		}
		byID[a.ID.String()] = a
	}
	return domain.DrawPages(date, pages, byID)
}

// CountRead counts one opening of an e-paper story.
func (v *Viewer) CountRead(date, id string) error {
	if !v.articles.Exists(id) {
		return ErrNoStory
	}
	return v.reads.Count(date, id)
}

// PopularItem is a story of "Most Popular Article".
type PopularItem struct {
	ID, Title, Image, Page string
	No, Reads              int
}

// Popular is a day's most opened e-paper stories (then the order they were
// printed in, while few have been read).
func (v *Viewer) Popular(date string) []PopularItem {
	ed, pages, err := v.editions.For(date)
	if err != nil {
		return []PopularItem{}
	}
	var order []string
	pageOf := map[string]domain.DrawnPage{}
	g, gno := "-", 0
	for _, p := range pages {
		if p.Group != g {
			g, gno = p.Group, 0
		}
		gno++
		for _, id := range p.Stories {
			order = append(order, id)
			pageOf[id] = domain.DrawnPage{No: p.No, GNo: gno, Name: domain.PageName(p.Name), Group: p.Group}
		}
	}
	count := map[string]int{}
	for _, r := range v.reads.ForDate(ed.Date) {
		count[r.ArticleID] = r.Count
	}
	sort.SliceStable(order, func(i, j int) bool { return count[order[i]] > count[order[j]] })
	if len(order) > 10 {
		order = order[:10]
	}
	byID := map[string]domain.Article{}
	for _, a := range v.articles.ByIDs(order) {
		byID[a.ID.String()] = a
	}
	out := []PopularItem{}
	for _, id := range order {
		a, ok := byID[id]
		if !ok {
			continue
		}
		p := pageOf[id]
		label := fmt.Sprintf("%d: %s", p.GNo, strings.ToUpper(p.Name))
		if p.Group != "" {
			label = p.Group + " " + label
		}
		out = append(out, PopularItem{ID: id, Title: a.Title, Image: a.ImageURL, Page: label, No: p.No, Reads: count[id]})
	}
	return out
}

// MirrorBase is the hosted site this copy takes its e-paper from ("": none).
func (v *Viewer) MirrorBase() string { return v.mirror.Base() }

// Ticker is the breaking news the e-paper shows: the hosted site's in a
// copy, else this site's latest stories.
func (v *Viewer) Ticker() []domain.Article {
	ids := v.mirror.Ticker()
	if len(ids) == 0 {
		return v.articles.Latest(12)
	}
	byID := map[string]domain.Article{}
	for _, a := range v.articles.ByIDs(ids) {
		byID[a.ID.String()] = a
	}
	out := make([]domain.Article, 0, len(ids))
	for _, id := range ids {
		if a, ok := byID[id]; ok {
			out = append(out, a)
		}
	}
	return out
}

// Export is an edition (the latest, or a day's) with every story on its
// pages and the page plans they are set on, for a copy.
func (v *Viewer) Export(date string) (domain.EdExport, error) {
	ed, pages, err := v.editions.For(date)
	if err != nil {
		return domain.EdExport{}, err
	}
	var ids []string
	for _, p := range pages {
		ids = append(ids, p.Stories...)
	}
	days := domain.PlanDays(pages)
	out := domain.EdExport{Date: ed.Date, Layout: ed.Layout, Pages: json.RawMessage(ed.Pages), Articles: []domain.Article{}, Plans: []domain.PrintPlan{}}
	if len(ids) > 0 {
		out.Articles = append(out.Articles, v.articles.ByIDs(ids)...)
	}
	if len(days) > 0 {
		out.Plans = append(out.Plans, v.plans.ForDates(days)...)
	}
	out.Dates = v.editions.Dates(14)
	out.Ticker = v.Ticker()
	return out, nil
}
