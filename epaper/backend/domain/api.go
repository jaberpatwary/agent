package domain

import (
	"encoding/json"
	"time"
)

// What the e-paper's other layers use of the domain, by name. The work is
// done by the code beside it, unchanged.

// Dhaka is Bangladesh time.
var Dhaka = dhaka

type (
	// PrintDay is one day's page plans of the Star's paper.
	PrintDay = printDay
	// DrawnPage is a printed page with its stories, for the template.
	DrawnPage = drawnPage
	// PageGroup is the Dhaka Edition or a supplement, with its pages.
	PageGroup = pageGroup
	// Teaser points the front page's readers to a story inside.
	Teaser = teaser
	// EdExport is one edition as /epaper/export hands it out.
	EdExport = edExport

	// A day's page maps as the Star's e-paper gives them, before they are
	// made into plans (MakePrintDay).
	MapDay  = mapDay
	MapEd   = mapEd
	MapPage = mapPage
	Rect    = rect
	Detail  = detail
)

const (
	// EditionLayout is the version of the layout rules.
	EditionLayout = editionLayout
	// MinEditionStories: below this the night's run waits for more news.
	MinEditionStories = minEditionStories
	// FirstEditionStories: a new portal waits for this many before its first
	// edition.
	FirstEditionStories = firstEditionStories
	// FullEditionStories: an edition with fewer stories is made again as
	// more arrives.
	FullEditionStories = fullEditionStories
)

// LayoutEdition places stories on the pages of the Star's paper of day.
func LayoutEdition(stories []Article, day time.Time) []EditionPage {
	return layoutEdition(stories, day)
}

// StoriesIn counts the stories of an edition.
func StoriesIn(ed Edition) int { return storiesIn(ed) }

// OnOwnPlans reports whether an edition was set on the Star's paper of its
// own date.
func OnOwnPlans(ed Edition) bool { return onOwnPlans(ed) }

// ReplaceIn swaps the stories of an edition's pages whose full text cannot
// be had (gone) for others of the day (stories); it returns how many.
func ReplaceIn(pages []EditionPage, stories []Article, printed func(ids []string) []Article, gone map[string]bool) int {
	return replaceIn(pages, stories, printed, gone)
}

// HasPrintDay reports whether the Star's paper of a date is known.
func HasPrintDay(date string) bool { return hasPrintDay(date) }

// AddPrintDay makes a day's plans known.
func AddPrintDay(d PrintDay) { addPrintDay(d) }

// AddPlan makes a stored day's plans known; false when it holds none.
func AddPlan(p PrintPlan) bool {
	var d printDay
	if json.Unmarshal([]byte(p.Plan), &d) == nil && len(d.Eds) > 0 {
		addPrintDay(d)
		return true
	}
	return false
}

// EdGroup is our name of one of the paper's editions ("" the Dhaka Edition).
func EdGroup(name string) (string, bool) { return edGroup(name) }

// Complete reports whether a day's paper is all up.
func Complete(m MapDay) bool { return complete(m) }

// MakePrintDay turns a day's page maps into its plans.
func MakePrintDay(m MapDay, det map[string]Detail) PrintDay { return makePrintDay(m, det) }

// DrawPages sets an edition's pages for the template.
func DrawPages(date string, pages []EditionPage, byID map[string]Article) ([]DrawnPage, []PageGroup, int) {
	return drawPages(date, pages, byID)
}

// PlanDays are the dates of the Star's papers an edition's pages are set on.
func PlanDays(pages []EditionPage) []string { return planDays(pages) }

// PageName is a page's name, as editions laid out before the pages were
// renamed have it.
func PageName(name string) string { return pageName(name) }

// BanglaDate is the Bangla calendar date of the paper's dateline.
func BanglaDate(t time.Time) string { return banglaDate(t) }

// Neighbour is the edition date step places from date in dates (newest
// first); First and Last are the newest and oldest.
func Neighbour(dates []string, date string, step int) string { return neighbour(dates, date, step) }
func First(s []string) string                                { return first(s) }
func Last(s []string) string                                 { return last(s) }

// The printed page's particulars, for the template.
func PaperDate(t time.Time) string            { return paperDate(t) }
func HijriDate(t time.Time) string            { return hijriDate(t) }
func VolNo(t time.Time) string                { return volNo(t) }
func JumpHead(title string) string            { return jumpHead(title) }
func FolioName(title string) string           { return folioName(title) }
func Caption(a Article) string                { return caption(a) }
func DeckOf(summary string) string            { return deckOf(summary) }
func PagesLine(pages []DrawnPage) string      { return pagesLine(pages) }
func FrontTeasers(pages []DrawnPage) []Teaser { return frontTeasers(pages) }
func BizTeaser(pages []DrawnPage) *Teaser     { return bizTeaser(pages) }
