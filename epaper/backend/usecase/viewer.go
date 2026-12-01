package usecase

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"epaper/backend/domain"
	"epaper/backend/repository"
)

// ErrNoStory: no story of the e-paper has that id.
var ErrNoStory = errors.New("no such story")

// Viewer is what the e-paper's pages show: an edition's pages drawn with
// their stories, the dates there are, the stories read most, the breaking
// news, an edition handed to another copy, the AI editor's notes.
type Viewer struct {
	ds       bool                         // the Daily Star edition (DS_EPAPER)
	editions repository.EditionRepository // the editions shown
	own      repository.EditionRepository // the copy's own (en_editions), handed to other copies
	stories  repository.DSStoryRepository // the Daily Star's stories (ds only)
	notes    repository.EditorNoteRepository
	articles ArticleSource
	reads    repository.ReadRepository
	plans    repository.PlanRepository
	mirror   *Mirror // nil: not a copy of the hosted site
}

// ViewerSources are the data the viewer shows: stories and notes are the
// Daily Star edition's (nil otherwise), mirror is set in a copy of the
// hosted site.
type ViewerSources struct {
	DS       bool
	Editions repository.EditionRepository
	Own      repository.EditionRepository
	Stories  repository.DSStoryRepository
	Notes    repository.EditorNoteRepository
	Articles ArticleSource
	Reads    repository.ReadRepository
	Plans    repository.PlanRepository
	Mirror   *Mirror
}

// NewViewer is the e-paper's pages over these sources.
func NewViewer(s ViewerSources) *Viewer {
	return &Viewer{ds: s.DS, editions: s.Editions, own: s.Own, stories: s.Stories, notes: s.Notes,
		articles: s.Articles, reads: s.Reads, plans: s.Plans, mirror: s.Mirror}
}

// DS tells the editions are the Daily Star edition.
func (v *Viewer) DS() bool { return v.ds }

// For is the edition of a day, or the latest before it ("": the latest).
func (v *Viewer) For(date string) (domain.Edition, []domain.EditionPage, error) {
	return v.editions.For(date)
}

// Dates is the days there are editions of, the latest first.
func (v *Viewer) Dates(n int) []string { return v.editions.Dates(n) }

// narrowNBSP turns the narrow no-break space some rewrites put inside a name
// or a date ("Sheikh Hasina", "16 December") into a plain no-break space:
// the e-paper's faces set the narrow one so thin it reads as no space at all
// ("SheikhHasina").
var narrowNBSP = strings.NewReplacer(" ", " ")

// Stories is the e-paper's stories by id, as the pages draw them.
func (v *Viewer) Stories(ids []string, date string) map[string]domain.Article {
	byID := map[string]domain.Article{}
	if len(ids) == 0 {
		return byID
	}
	if v.ds {
		day, _ := time.ParseInLocation("2006-01-02", date, domain.Dhaka)
		for _, st := range v.stories.ByIDs(ids) {
			byID[st.ID.String()] = st.Article(day)
		}
		return byID
	}
	for _, a := range v.articles.ByIDs(ids) {
		if domain.PlaceholderImage(a.ImageURL) { // an outlet's "no image" picture
			a.ImageURL = ""
		}
		a.Title, a.Summary, a.Content = narrowNBSP.Replace(a.Title), narrowNBSP.Replace(a.Summary), narrowNBSP.Replace(a.Content)
		byID[a.ID.String()] = a
	}
	return byID
}

// Draw draws an edition's pages with their stories (every story of every
// page, its fillers too): the Daily Star edition's by its own plans.
func (v *Viewer) Draw(date string, pages []domain.EditionPage) ([]domain.DrawnPage, []domain.PageGroup, int, []string) {
	var ids []string
	for _, p := range pages {
		ids = append(ids, p.Stories...)
		ids = append(ids, p.Fillers...)
	}
	byID := v.Stories(ids, date)
	if v.ds {
		drawn, groups, main := domain.DrawPagesWith(date, pages, byID, domain.DSPlanByKey, true)
		return drawn, groups, main, ids
	}
	drawn, groups, main := domain.DrawPages(date, pages, byID)
	return drawn, groups, main, ids
}

// CountRead counts one opening of a story of a day's e-paper.
func (v *Viewer) CountRead(date, id string) error {
	exists := false
	if v.ds {
		exists = v.stories.Exists(id)
	} else {
		exists = v.articles.Exists(id)
	}
	if !exists {
		return ErrNoStory
	}
	return v.reads.Count(date, id)
}

// PopularItem is a story of "Most Popular Article".
type PopularItem struct {
	ID, Title, Image, Page string
	No, Reads              int
}

// Popular is a day's ten most opened stories (then the order they were
// printed in, while few have been read).
func (v *Viewer) Popular(date string) []PopularItem {
	out := []PopularItem{}
	ed, pages, err := v.editions.For(date)
	if err != nil {
		return out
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
	byID := v.Stories(order, ed.Date)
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

// Ticker is the breaking news the e-paper shows: the Daily Star edition's
// is the Star's own latest stories; a copy's, the hosted site's; else this
// site's latest English stories.
func (v *Viewer) Ticker() []domain.Article {
	if v.ds {
		now := time.Now().In(domain.Dhaka)
		var out []domain.Article
		for _, st := range v.stories.Latest(12) {
			out = append(out, st.Article(now))
		}
		return out
	}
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

// Export is an edition of the copy's own (the latest, or a day's) with every
// story on its pages and the page plans they are set on, for another copy.
func (v *Viewer) Export(date string) (domain.EdExport, error) {
	ed, pages, err := v.own.For(date)
	if err != nil {
		return domain.EdExport{}, err
	}
	var ids []string
	for _, p := range pages {
		ids = append(ids, p.Stories...)
	}
	out := domain.EdExport{Date: ed.Date, Layout: ed.Layout, Pages: json.RawMessage(ed.Pages), Articles: []domain.Article{}, Plans: []domain.PrintPlan{}}
	if len(ids) > 0 {
		out.Articles = append(out.Articles, v.articles.ByIDs(ids)...)
	}
	out.Plans = append(out.Plans, v.plans.ForDates(domain.PlanDays(pages))...)
	out.Dates = v.own.Dates(14)
	out.Ticker = v.Ticker()
	return out, nil
}

// SavedStory is a story of a day's edition as a reader's favourites keep it.
type SavedStory struct {
	Page              int
	PageName          string
	Title, Image, URL string
}

// Story is a story of a day's edition: the page it begins on and what the
// favourites list shows of it.
func (v *Viewer) Story(date, id string) (SavedStory, error) {
	ed, pages, err := v.editions.For(date)
	if err != nil || ed.Date != date {
		return SavedStory{}, ErrNoStory
	}
	no, label, ok := domain.StoryPage(pages, id)
	st, found := v.Stories([]string{id}, date)[id]
	if !ok || !found {
		return SavedStory{}, ErrNoStory
	}
	return SavedStory{Page: no, PageName: label, Title: st.Title, Image: st.ImageURL}, nil
}

// NoteRow is a story in the AI editor's notes.
type NoteRow struct{ Title, URL, Desk, From string }

// EditorNotes is the AI editor's work on an edition (date "": the latest):
// the front and back pages it chose, the stories it put on other desks, the
// problems it found; and the days it has notes of.
type EditorNotes struct {
	Dates       []string
	Found       bool
	Note        domain.DSEditorNote
	Front, Back []NoteRow
	Moved       []NoteRow
	Issues      []domain.DSIssue
}

// Notes is the AI editor's notes of a day (Daily Star edition only).
func (v *Viewer) Notes(date string) EditorNotes {
	var out EditorNotes
	if v.notes == nil {
		return out
	}
	out.Dates = v.notes.Dates(60)
	note, ok := v.notes.Get(date)
	if !ok {
		return out
	}
	var front, back []string
	var desks map[string]string
	json.Unmarshal([]byte(note.Front), &front)
	json.Unmarshal([]byte(note.Back), &back)
	json.Unmarshal([]byte(note.Desks), &desks)
	json.Unmarshal([]byte(note.Issues), &out.Issues)
	ids := append(append([]string{}, front...), back...)
	for id := range desks {
		ids = append(ids, id)
	}
	byID := map[string]domain.DSStory{}
	for _, st := range v.stories.Titles(ids) {
		byID[st.ID.String()] = st
	}
	rows := func(ids []string) []NoteRow {
		var r []NoteRow
		for _, id := range ids {
			if st, ok := byID[id]; ok {
				r = append(r, NoteRow{Title: st.Title, URL: st.URL, Desk: st.Desk})
			}
		}
		return r
	}
	for id, m := range desks {
		from, to, _ := strings.Cut(m, ">")
		if st, ok := byID[id]; ok {
			out.Moved = append(out.Moved, NoteRow{Title: st.Title, URL: st.URL, Desk: to, From: from})
		}
	}
	sort.Slice(out.Moved, func(i, j int) bool { return out.Moved[i].Title < out.Moved[j].Title })
	out.Found, out.Note, out.Front, out.Back = true, note, rows(front), rows(back)
	return out
}
