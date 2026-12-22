package english

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Steps 3 and 4: the edition. Every story the site published the day before
// is printed, whole, on the pages of its desk, set like The Daily Star's own
// pages (its page plans, epbeta): the front page takes the day's stories the
// site's home page held highest, the back page the next; each desk then gets
// as many pages as its stories need, in the paper's order; a desk with
// nothing new prints its latest stories, dated. What a box cannot hold goes
// on in the continuation pages ("SEE PAGE 2" … "FROM PAGE 1"), so no story is
// cut short.

// dsEditionLayout is the version of these rules: an edition made by older
// ones is laid out again.
const dsEditionLayout = 9

// dsEditionsTable keeps the Daily Star editions, apart from the editions of
// the copy's own (or the hosted site's) e-paper.
const dsEditionsTable = "ds_editions"

// The plans each desk's pages are set by: the titles of the Star's pages
// that print its stories, best first.
var dsDeskTitles = map[string][]string{
	deskNational:  {"NEWS"},
	deskCity:      {"CITY"},
	deskDistrict:  {"NEWS"},
	deskWorld:     {"INTERNATIONAL"},
	deskEditorial: {"EDITORIAL"},
	deskOpinion:   {"OPINION"},
	deskArts:      {"ART&ENT", "SHOWBIZ"},
	deskSports:    {"SPORT"},
	deskBooks:     {"LITERATURE", "DS"},
	deskLaw:       {"LAW"},
	deskHealth:    {"HEALTH"},
	deskSlowReads: {"UNHEARD", "BIG", "GEOPOLITICAL", "INFOCUS"},
	deskDS:        {"ROUNDTABLE", "DS"},
	deskWeekend:   {"WEEKEND"},
	deskTech:      {"NEWS"},
	deskBusiness:  {"BIZFRONT", "BIZINNER", "BIZINNER", "BIZBACK"},
	deskLifestyle: {"LS"},
	deskYouth:     {"RS", "CAMPUS"},
}

// The desks of the weekly pages, after Art & Entertainment, in this order.
var dsWeeklyDesks = []string{deskBooks, deskLaw, deskHealth, deskSlowReads, deskDS, deskWeekend, deskTech, deskPhoto}

// The supplements: their desk, and the edition of the Star's that holds
// their plans.
var dsSupplements = []struct{ group, desk, edition string }{
	{"Business", deskBusiness, "Business"},
	{"Rising Star", deskYouth, "Rising Star"},
	{"Lifestyle", deskLifestyle, "Lifestyle"},
}

// dsPageTitle is the title a desk's page prints in its folio.
func dsPageTitle(desk, planTitle string) string {
	switch desk {
	case deskTech:
		return "TECH & STARTUP"
	case deskPhoto:
		return "IN PICTURES"
	case deskSlowReads:
		return "SLOW READS"
	case deskBooks:
		if planTitle == "DS" {
			return "BOOKS"
		}
	case deskDS:
		if planTitle == "DS" {
			return "STAR FEATURES"
		}
	}
	return planTitle
}

// planRef is one of the Star's page plans, by its key.
type planRef struct {
	key  string
	page printPage
}

// dsPlans finds the plans of the Star's pages: of the day's paper first,
// then of the other days known, the latest first.
type dsPlans struct {
	day  printDay
	days []printDay // the others, the latest first
}

func newDSPlans(day time.Time) dsPlans {
	pd := printDayFor(day)
	var others []printDay
	all := allPrintDays()
	for i := len(all) - 1; i >= 0; i-- {
		if all[i].Date != pd.Date {
			others = append(others, all[i])
		}
	}
	return dsPlans{day: pd, days: others}
}

// edition is the pages of the edition named ed, in their order: the day's,
// else of the latest day that had it; then, for more pages, the other days'
// inside pages (all but the edition's first).
func (p dsPlans) edition(ed string) []planRef {
	var out []planRef
	for _, d := range append([]printDay{p.day}, p.days...) {
		for ei, e := range d.Eds {
			if e.Name != ed {
				continue
			}
			for i, pg := range e.Pages {
				if pg.capacity() == 0 || (len(out) > 0 && i == 0) {
					continue
				}
				out = append(out, planRef{layoutKey(d, ei, pg.No), dsClean(pg)})
			}
		}
	}
	return out
}

// titled are the pages titled t, in edition ed ("" any): the day's first,
// in its order, then the other days'.
func (p dsPlans) titled(ed, t string) []planRef {
	var out []planRef
	for _, d := range append([]printDay{p.day}, p.days...) {
		for ei, e := range d.Eds {
			if ed != "" && e.Name != ed {
				continue
			}
			for _, pg := range e.Pages {
				if pg.Title == t && pg.capacity() > 0 {
					out = append(out, planRef{layoutKey(d, ei, pg.No), dsClean(pg)})
				}
			}
		}
	}
	return out
}

// article is the story as the e-paper draws it: the site's text and photo,
// its byline, kicker and caption; dated when it is older than the edition's
// day (a desk's latest story on a day it had nothing new).
func (s DSStory) article(day time.Time) Article {
	a := Article{ID: s.ID, Title: s.Title, Summary: s.Lede, Content: s.Body, ImageURL: s.Photo, SourceName: "The Daily Star",
		SourceURL: s.URL, Section: s.Desk, PublishedAt: s.PublishedAt, CreatedAt: s.CreatedAt,
		Byline: s.Byline, Kicker: s.Kicker, PhotoCaption: s.PhotoCaption, FromDS: true}
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, dhaka).AddDate(0, 0, -1)
	if s.PublishedAt.Before(start) {
		a.Dated = strings.ToUpper(s.PublishedAt.In(dhaka).Format("2 January 2006"))
	}
	return a
}

// bylineOf is a byline as the paper prints it: the names in capitals, a place
// as it is, several names joined by "and" ("JAGARAN CHAKMA and REFAYET ULLAH
// MIRDHA", "OUR CORRESPONDENT, Gazipur").
func bylineOf(byline string) string {
	var parts []string
	for _, p := range strings.Split(byline, "|") {
		p = strings.TrimSpace(p)
		if len([]rune(p)) <= 2 { // a writer's initial, set in place of a photo
			continue
		}
		name, place, ok := strings.Cut(p, ",")
		if ok {
			p = strings.ToUpper(strings.TrimSpace(name)) + ", " + strings.TrimSpace(place)
		} else {
			p = strings.ToUpper(p)
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, " and ")
}

var creditRe = regexp.MustCompile(`(?i)\b(?:file\s+)?(?:photos?|visual|illustration|images?|graphics?)\s*:`)

// creditOf splits a photo's caption into the caption and the credit it ends
// with: the last "Photo: …" (or "Visual:", "Illustration:" …) of it, if
// short ("File photo: A drone on show. Photo: Reuters" is credited
// "Photo: Reuters"); a caption that is no more than "File photo" is that.
func creditOf(caption string) (string, string) {
	caption = strings.TrimSpace(caption)
	if m := creditRe.FindAllStringIndex(caption, -1); len(m) > 0 {
		at := m[len(m)-1][0]
		if c := strings.TrimSpace(caption[at:]); len([]rune(c)) <= 60 {
			return strings.TrimSpace(caption[:at]), c
		}
	}
	if strings.EqualFold(strings.Trim(caption, " ."), "file photo") {
		return "", "File photo"
	}
	return caption, ""
}

// photoCredit is the credit a photo's caption ends with, as the paper prints
// it ("PHOTO: RAJIB RAIHAN"); "" when the caption gives none.
func photoCredit(a Article) string {
	if !a.FromDS {
		return "PHOTO: COLLECTED"
	}
	_, c := creditOf(a.PhotoCaption)
	return strings.ToUpper(c)
}

// photoCaption is a photo's caption without its credit; a story's first
// sentence when its photo has none.
func photoCaption(a Article) string {
	if a.FromDS {
		if c, _ := creditOf(a.PhotoCaption); c != "" {
			return c
		}
	}
	return caption(a)
}

// dsPhotograph tells a story's picture is a photograph, its caption's
// credit says ("Photo: Star", "File photo"), not a graphic or a map.
func dsPhotograph(s DSStory) bool {
	_, c := creditOf(s.PhotoCaption)
	c = strings.ToLower(c)
	return strings.HasPrefix(c, "photo") || strings.HasPrefix(c, "file photo")
}

// dsScore is how much a story counts: its weight on the site's home page,
// more for an Editor's Pick; a story the home page never showed counts 0.
func dsScore(s DSStory, ranks map[string]DSRank) float64 {
	r := ranks[s.URL]
	v := r.Score
	if r.Pick {
		v += 0.5
	}
	return v
}

// dsBuilder lays out one edition.
type dsBuilder struct {
	plans  dsPlans
	byDesk map[string][]DSStory // the day's stories not placed yet, by desk, the most counted first
	older  map[string][]DSStory // each desk's stories of the days before, the latest first
	photos []DSStory            // the day's stories with a photo, the most counted first
}

// takeIDs takes the stories of ids, in their order, at most n (those of the
// day not placed yet).
func (b *dsBuilder) takeIDs(ids []string, n int) []DSStory {
	var out []DSStory
	for _, id := range ids {
		if len(out) >= n {
			break
		}
		for d, list := range b.byDesk {
			for i, s := range list {
				if s.ID.String() == id {
					out = append(out, s)
					b.byDesk[d] = append(list[:i:i], list[i+1:]...)
					break
				}
			}
		}
	}
	return out
}

func (b *dsBuilder) take(desks []string, n int) []DSStory {
	if n <= 0 {
		return nil
	}
	var cands []DSStory
	for _, d := range desks {
		cands = append(cands, b.byDesk[d]...)
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].score > cands[j].score })
	if n > len(cands) {
		n = len(cands)
	}
	picked := cands[:n]
	taken := map[string]bool{}
	for _, s := range picked {
		taken[s.ID.String()] = true
	}
	for _, d := range desks {
		var rest []DSStory
		for _, s := range b.byDesk[d] {
			if !taken[s.ID.String()] {
				rest = append(rest, s)
			}
		}
		b.byDesk[d] = rest
	}
	return picked
}

// dsLeast is how many stories a page takes at least: three fifths of its
// boxes, so no page is left to one or two long stories while the desk has
// more (what its boxes cannot hold goes on in the continuation pages).
func dsLeast(capacity int) int { return max(1, (capacity*3+4)/5) }

// deskPages sets a desk's stories on as many pages as they need: each page
// takes the next stories, at least dsLeast of them, then while their text
// is about what its boxes hold (and a few more, set under stories too short
// for their boxes).
func (b *dsBuilder) deskPages(desk, group string, plans []planRef, max int) []EditionPage {
	list := b.byDesk[desk]
	b.byDesk[desk] = nil
	var out []EditionPage
	if len(plans) == 0 {
		return out
	}
	for i := 0; len(list) > 0 && i < max; i++ {
		pr := plans[min(i, len(plans)-1)]
		if i >= len(plans) && len(plans) > 1 {
			pr = plans[1+(i-1)%(len(plans)-1)] // more inside pages, not another front
		}
		room, cp := pr.page.textNeed(), pr.page.capacity()
		least := dsLeast(cp)
		var take []DSStory
		sum := 0
		for len(list) > 0 && len(take) < cp+2 {
			s := list[0]
			if len(take) >= least && sum+s.Chars > room*13/10 {
				break
			}
			take = append(take, s)
			sum += s.Chars
			list = list[1:]
		}
		out = append(out, dsPage(desk, group, pr, take))
	}
	if len(list) > 0 && len(out) > 0 { // past the most pages: the rest goes on the last page, then on the continuation pages
		last := &out[len(out)-1]
		for _, s := range list {
			last.Stories = append(last.Stories, s.ID.String())
		}
	}
	return out
}

func dsPage(desk, group string, pr planRef, stories []DSStory) EditionPage {
	p := EditionPage{Name: dsPageTitle(desk, pr.page.Title), Group: group, Layout: pr.key, Desk: desk, Stories: []string{}}
	if p.Name != pr.page.Title {
		p.Title = p.Name
	}
	for _, s := range stories {
		p.Stories = append(p.Stories, s.ID.String())
	}
	return p
}

// olderPage is a desk's page on a day it has nothing new: its latest
// stories, dated; or, with none at all, the desk's page, empty. The stories
// it prints are no filler elsewhere.
func (b *dsBuilder) olderPage(desk, group string, plans []planRef) []EditionPage {
	if len(plans) == 0 {
		return nil
	}
	pr := plans[0]
	var take []DSStory
	sum := 0
	list := b.older[desk]
	cp := pr.page.capacity()
	for len(list) > 0 {
		s := list[0]
		if len(take) >= cp || (len(take) >= dsLeast(cp) && sum+s.Chars > pr.page.textNeed()*13/10) {
			break
		}
		take = append(take, s)
		sum += s.Chars
		list = list[1:]
	}
	b.older[desk] = list
	p := dsPage(desk, group, pr, take)
	p.Older = true
	return []EditionPage{p}
}

// editorialPage is the editorial page: the day's editorials (else the
// latest two, dated), then the op-eds it has room for, the opinion page
// keeping one of the day's at least.
func (b *dsBuilder) editorialPage(plans []planRef) []EditionPage {
	if len(plans) == 0 {
		return nil
	}
	pr := plans[0]
	eds := b.byDesk[deskEditorial]
	b.byDesk[deskEditorial] = nil
	older := len(eds) == 0
	if older {
		n := min(2, len(b.older[deskEditorial]))
		eds = append(eds, b.older[deskEditorial][:n]...)
		b.older[deskEditorial] = b.older[deskEditorial][n:]
	}
	if room := min(pr.page.capacity()-len(eds), len(b.byDesk[deskOpinion])-1); room > 0 {
		eds = append(eds, b.take([]string{deskOpinion}, room)...)
	}
	p := dsPage(deskEditorial, "", pr, eds)
	p.Older = older
	return []EditionPage{p}
}

// fillers are the latest older stories of desks, about chars of their text
// in all, for a group's continuation pages to end on.
func (b *dsBuilder) fillers(desks []string, chars int) []string {
	var cands []DSStory
	for _, d := range desks {
		cands = append(cands, b.older[d]...)
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].PublishedAt.After(cands[j].PublishedAt) })
	used := map[string]bool{}
	var out []string
	for _, s := range cands {
		if chars <= 0 {
			break
		}
		out = append(out, s.ID.String())
		used[s.ID.String()] = true
		chars -= s.Chars
	}
	for _, d := range desks {
		var rest []DSStory
		for _, s := range b.older[d] {
			if !used[s.ID.String()] {
				rest = append(rest, s)
			}
		}
		b.older[d] = rest
	}
	return out
}

// dsNews are the desks whose stories may fill each other's pages.
var dsNews = map[string]bool{deskNational: true, deskCity: true, deskDistrict: true, deskWorld: true}

// topUp gives a page whose boxes its stories leave with room (a thin desk's,
// or long stories in small boxes and short ones in big boxes) more stories,
// for epaper.js to set in that room (under a story, going on to the
// continuation pages if need be): a news page (or the back page) the
// stories other news pages have no box for and no room for either; another
// desk's page the desk's own older stories, dated. It returns how much room
// is left still, for older stories (fillers) to fill.
func (b *dsBuilder) topUp(pages []EditionPage, fits []dsFit, chars map[string]int) map[string]int {
	gap := func(i int) int {
		g := fits[i].free
		for _, id := range fits[i].spares {
			g -= chars[id] + dsHeadChars
		}
		return g
	}
	need := func(i int) int { // room worth filling: a tenth of the page's text
		pg, ok := dsPlanByKey(pages[i].Layout)
		if !ok {
			return 1 << 30
		}
		return max(600, pg.textNeed()/10)
	}
	news := func(p EditionPage) bool { return dsNews[p.Desk] && !p.Older && !p.Cont }
	move := func(from, to int, id string) {
		st := pages[from].Stories
		for k, x := range st {
			if x == id {
				pages[from].Stories = append(st[:k:k], st[k+1:]...)
				break
			}
		}
		pages[to].Stories = append(pages[to].Stories, id)
		var sp []string
		for _, x := range fits[from].spares {
			if x != id {
				sp = append(sp, x)
			}
		}
		fits[from].spares = sp
		fits[from].over -= min(fits[from].over, chars[id])
		fits[to].spares = append(fits[to].spares, id)
	}
	for i := range pages {
		p := pages[i]
		if p.Cont || p.Layout == dsPhotosKey || p.Desk == "front" || p.Desk == deskPhoto {
			continue
		}
		if p.Older || (!dsNews[p.Desk] && p.Desk != "back") {
			// (A news desk's page of older stories takes its own first.)
			for gap(i) > need(i) && len(b.older[p.Desk]) > 0 {
				s := b.older[p.Desk][0]
				b.older[p.Desk] = b.older[p.Desk][1:]
				pages[i].Stories = append(pages[i].Stories, s.ID.String())
				fits[i].spares = append(fits[i].spares, s.ID.String())
			}
			if !dsNews[p.Desk] {
				continue
			}
		}
		for gap(i) > need(i) {
			// A story another news page has no box for, and no room left
			// for either: that page loses no room it would fill.
			from, id := -1, ""
			for j := range pages {
				if j == i || !news(pages[j]) {
					continue
				}
				for _, x := range fits[j].spares {
					if gap(j)+chars[x]+dsHeadChars <= 0 && (id == "" || chars[x] > chars[id]) {
						from, id = j, x
					}
				}
			}
			if id == "" {
				break
			}
			move(from, i, id)
		}
	}
	left := map[string]int{}
	for i, p := range pages {
		if g := gap(i); g > need(i) && !p.Cont && p.Layout != dsPhotosKey {
			left[p.Group] += g
		}
	}
	return left
}

// leftovers are the day's stories no page has taken (there should be none),
// by desk.
func (b *dsBuilder) leftovers() []string {
	desks := make([]string, 0, len(b.byDesk))
	for d := range b.byDesk {
		desks = append(desks, d)
	}
	sort.Strings(desks)
	var out []string
	for _, d := range desks {
		for _, s := range b.byDesk[d] {
			out = append(out, s.ID.String())
		}
		b.byDesk[d] = nil
	}
	return out
}

// dsHeadChars is about how much room a headline set over a story under
// another takes, in characters of text.
const dsHeadChars = 80

// dsFit is how a page's text sits in its boxes, drawn: about how much goes
// on to the continuation pages, how much room its boxes leave, and the
// stories no box took.
type dsFit struct {
	over, free int
	spares     []string
}

// dsMeasure draws pages as the e-paper draws them and tells, for each, about
// how much of its text its boxes will not hold (what a box's story, or IN
// BRIEF column, has more than the box holds, and the spares no box has room
// left to take whole) and how much room they leave; and whose photos the
// pages show.
func dsMeasure(date string, pages []EditionPage, byID map[string]Article) ([]dsFit, map[string]bool) {
	drawn, _, _ := drawPagesWith(date, pages, byID, dsPlanByKey, true)
	fits := make([]dsFit, len(drawn))
	shown := map[string]bool{}
	for i, d := range drawn {
		if d.Key == dsPhotosKey {
			continue
		}
		rest, free, spare := 0, 0, 0
		for _, b := range d.Boxes {
			if !b.Has {
				continue
			}
			area, n := b.W*b.H, 0
			switch b.Kind {
			case "photo":
				shown[b.Story.ID.String()] = true
				continue
			case "story":
				if b.Story.ImageURL != "" && len(b.Pics) > 0 {
					shown[b.Story.ID.String()] = true
					for _, q := range b.Pics {
						area -= q[2] * q[3]
					}
				}
				n = textLen(b.Story)
			case "brief":
				for _, a := range b.Briefs {
					n += textLen(a) + dsHeadChars
				}
			default:
				continue
			}
			if room := int(float64(area) * textPerArea); n > room {
				rest += n - room
			} else {
				free += room - n
			}
		}
		for _, a := range d.Spares {
			spare += textLen(a) + dsHeadChars
			fits[i].spares = append(fits[i].spares, a.ID.String())
		}
		// (A spare set in a box's room goes on with its rest there; about
		// a tenth of that room stays empty.)
		fits[i].over = rest + max(0, spare-free*9/10)
		fits[i].free = free
	}
	return fits, shown
}

// layoutDSEdition lays out the edition of day from its stories (the day
// before's), the desks' older stories and the home page's ranks.
func layoutDSEdition(stories, older []DSStory, ranks map[string]DSRank, day time.Time, picks dsPicks) []EditionPage {
	b := &dsBuilder{plans: newDSPlans(day), byDesk: map[string][]DSStory{}, older: map[string][]DSStory{}}
	byID := map[string]Article{}
	for _, s := range stories {
		if s.Chars <= 0 || s.Desk == deskVideo {
			continue
		}
		s.score = dsScore(s, ranks)
		b.byDesk[s.Desk] = append(b.byDesk[s.Desk], s)
		byID[s.ID.String()] = s.article(day)
		if s.Photo != "" {
			b.photos = append(b.photos, s)
		}
	}
	for d := range b.byDesk {
		l := b.byDesk[d]
		sort.SliceStable(l, func(i, j int) bool {
			if l[i].score != l[j].score {
				return l[i].score > l[j].score
			}
			return l[i].Chars > l[j].Chars
		})
	}
	sort.SliceStable(b.photos, func(i, j int) bool { return b.photos[i].score > b.photos[j].score })
	for _, s := range older {
		if _, dup := byID[s.ID.String()]; dup || s.Chars <= 0 || s.Desk == deskVideo {
			continue
		}
		b.older[s.Desk] = append(b.older[s.Desk], s)
		byID[s.ID.String()] = s.article(day)
	}
	date := day.Format("2006-01-02")
	dhaka := "Dhaka Edition"
	first := func(t string) []planRef { return b.plans.titled(dhaka, t) }
	news := first("NEWS")

	// The front page: the day's top stories, the lead first; the back page:
	// the next.
	// The AI editor's choice first (dseditor.go), the rest by the home page.
	var front, back []EditionPage
	if fp := first("FRONT"); len(fp) > 0 {
		cp := fp[0].page.capacity()
		top := b.takeIDs(picks.Front, cp)
		top = append(top, b.take([]string{deskNational, deskCity, deskDistrict, deskBusiness, deskWorld}, cp-len(top))...)
		front = append(front, dsPage("front", "", fp[0], top))
	}
	if bp := first("BACK"); len(bp) > 0 {
		cp := bp[0].page.capacity()
		top := b.takeIDs(picks.Back, cp)
		top = append(top, b.take([]string{deskNational, deskCity, deskDistrict, deskWorld, deskTech}, cp-len(top))...)
		back = append(back, dsPage("back", "", bp[0], top))
	}
	// Each desk's pages, in the paper's order; a desk no page of the papers
	// known is titled for has news pages.
	pagesOf := func(desk, group string, plans []planRef) []EditionPage {
		if len(plans) == 0 {
			plans = news
		}
		if len(b.byDesk[desk]) == 0 {
			return b.olderPage(desk, group, plans)
		}
		return b.deskPages(desk, group, plans, 12)
	}
	// The day's news pages: the first (page 2) and the third on (page 9) are
	// the national desk's, the second (page 4) the districts'.
	var natPlans, district []planRef
	switch {
	case len(news) >= 3:
		natPlans = append(append(natPlans, news[0]), news[2:]...)
		district = news[1:2]
	case len(news) == 2:
		natPlans, district = news[:1], news[1:2]
	default:
		natPlans, district = news, news
	}
	nat := pagesOf(deskNational, "", natPlans)
	var natFirst, natRest []EditionPage
	if len(nat) > 0 {
		natFirst, natRest = nat[:1], nat[1:]
	}
	city := pagesOf(deskCity, "", first("CITY"))
	dist := pagesOf(deskDistrict, "", append(append([]planRef{}, district...), news...))
	world := pagesOf(deskWorld, "", first("INTERNATIONAL"))
	edPlans := first("EDITORIAL")
	if len(edPlans) == 0 {
		edPlans = news
	}
	editorial := b.editorialPage(edPlans)
	opinion := pagesOf(deskOpinion, "", first("OPINION"))
	arts := pagesOf(deskArts, "", append(first("ART&ENT"), first("SHOWBIZ")...))
	var weekly []EditionPage
	for _, d := range dsWeeklyDesks {
		var plans []planRef
		for _, t := range dsDeskTitles[d] {
			plans = append(plans, b.plans.titled(dhaka, t)...)
		}
		switch d {
		case deskTech:
			plans = news
		case deskPhoto:
			// The desk's own photo stories, whole, then the day's photographs.
			if len(b.byDesk[deskPhoto]) > 0 {
				weekly = append(weekly, b.deskPages(deskPhoto, "", news, 12)...)
			}
			weekly = append(weekly, EditionPage{Name: dsPageTitle(deskPhoto, ""), Title: dsPageTitle(deskPhoto, ""),
				Layout: dsPhotosKey, Desk: deskPhoto, Stories: []string{}})
			continue
		}
		weekly = append(weekly, pagesOf(d, "", plans)...)
	}
	sport := pagesOf(deskSports, "", first("SPORT"))
	var supps [][]EditionPage
	for _, sp := range dsSupplements {
		plans := b.plans.edition(sp.edition)
		if sp.desk == deskYouth {
			plans = append(plans, b.plans.edition("Campus")...)
		}
		pages := pagesOf(sp.desk, sp.group, plans)
		for i := range pages {
			pages[i].Group = sp.group
		}
		supps = append(supps, pages)
	}
	// A story of the day no page took (there should be none) goes on with
	// the news pages' spares.
	if left := b.leftovers(); len(left) > 0 {
		var host *EditionPage
		switch {
		case len(natRest) > 0:
			host = &natRest[len(natRest)-1]
		case len(natFirst) > 0:
			host = &natFirst[0]
		case len(front) > 0:
			host = &front[0]
		}
		if host != nil {
			host.Stories = append(host.Stories, left...)
		}
	}
	// The pages drawn as the e-paper draws them tell where boxes have room
	// left (and the page more stories to set there), how much text goes on
	// to the continuation pages, and whose photos are shown already.
	var inside []EditionPage
	for _, list := range [][]EditionPage{natFirst, city, dist, world, editorial, opinion, arts, natRest, weekly} {
		inside = append(inside, list...)
	}
	end := append(append([]EditionPage{}, sport...), back...)
	all := append(append(append([]EditionPage{}, front...), inside...), end...)
	for _, s := range supps {
		all = append(all, s...)
	}
	chars := map[string]int{}
	for _, s := range append(append([]DSStory{}, stories...), older...) {
		chars[s.ID.String()] = s.Chars
	}
	fits, _ := dsMeasure(date, all, byID)
	gaps := b.topUp(all, fits, chars)
	fits, shown := dsMeasure(date, all, byID)
	// The photo page: the day's photographs no other page shows, the most
	// counted stories' first, then those shown; photographs before a
	// graphic, a map or an illustration.
	for i := range all {
		if all[i].Layout != dsPhotosKey {
			continue
		}
		for _, again := range []bool{false, true} {
			for _, real := range []bool{true, false} {
				for _, s := range b.photos {
					if len(all[i].Stories) < dsPhotoCount && shown[s.ID.String()] == again && dsPhotograph(s) == real {
						all[i].Stories = append(all[i].Stories, s.ID.String())
					}
				}
			}
		}
	}
	sum := func(from, to int) int {
		n := 0
		for _, f := range fits[from:to] {
			n += f.over
		}
		return n
	}

	// The continuation pages: the front page's after it, the Dhaka Edition's
	// others before the Sport page (one run through them all, in the pages'
	// order), each supplement's at its end; the last ends on older stories,
	// dated, should it have room left.
	nf, ni, ne := len(front), len(inside), len(end)
	room := dsContRoom("")
	frontOver, dhakaOver := sum(0, nf), sum(0, nf+ni+ne)
	n := dsContCount(dhakaOver, room)
	nFront := 0
	if frontOver > 0 && n > 0 {
		nFront = min(n, max(1, int(math.Round(float64(frontOver)/float64(room)))))
	}
	conts := dsContPages("", n)
	if n > 0 {
		conts[n-1].Fillers = b.fillers([]string{deskNational, deskCity, deskDistrict, deskWorld, deskSports, deskArts}, max(0, n*room-dhakaOver)*3/2+gaps[""])
	}
	out := append([]EditionPage{}, all[:nf]...)
	out = append(out, conts[:nFront]...)
	out = append(out, all[nf:nf+ni]...)
	out = append(out, conts[nFront:]...)
	out = append(out, all[nf+ni:nf+ni+ne]...)
	at := nf + ni + ne
	for k, sp := range dsSupplements {
		pages := all[at : at+len(supps[k])]
		o, r := sum(at, at+len(pages)), dsContRoom(sp.group)
		at += len(pages)
		c := dsContPages(sp.group, dsContCount(o, r))
		if len(c) > 0 {
			c[len(c)-1].Fillers = b.fillers([]string{sp.desk}, max(0, len(c)*r-o)*3/2+gaps[sp.group])
		}
		out = append(out, pages...)
		out = append(out, c...)
	}
	for i := range out {
		out[i].No = i + 1
	}
	return out
}

// The synthetic plans: the continuation pages' one box that the rest of
// stories run through, column by column, and the photo page's grid.
const (
	dsContKey    = "ds/cont"
	dsPhotosKey  = "ds/photos"
	dsPhotoCount = 6
)

// dsPageSize is a group's page size and where its stories start: the
// broadsheet's, or the weekly tabloids'.
func dsPageSize(group string) (w, h, top, margin int) {
	switch group {
	case "Rising Star", "Lifestyle", "Campus":
		return 792, 1008, 60, 24
	case "Business":
		return 1008, 1548, 112, 36
	}
	return 1008, 1548, 100, 36
}

// dsContRoom is about how much text a continuation page of a group holds.
func dsContRoom(group string) int {
	w, h, top, m := dsPageSize(group)
	return int(float64((w-2*m)*(h-top-m)) * textPerArea)
}

// dsContCount is how many continuation pages about over characters of text
// take, room a page, with some to spare: what goes on is more than drawn
// here (stories set under others in the pages' room go on too), and room
// left over is filled with older stories (fillers) or larger type, while
// too little room only smaller type can help.
func dsContCount(over, room int) int {
	if over <= 0 || room <= 0 {
		return 0
	}
	return max(1, int(math.Ceil(float64(over)*1.15/float64(room))))
}

// dsContPages are n continuation pages of a group.
func dsContPages(group string, n int) []EditionPage {
	var out []EditionPage
	name := "NEWS"
	switch group {
	case "Business":
		name = "BIZINNER"
	case "Rising Star", "Lifestyle":
		name = group
	}
	for i := 0; i < n; i++ {
		out = append(out, EditionPage{Name: name, Group: group, Layout: dsContKey + "/" + group, Cont: true, Stories: []string{}})
	}
	return out
}

// dsPlanByKey is a page's plan: one of the Star's, or a synthetic one.
func dsPlanByKey(key string) (printPage, bool) {
	switch {
	case strings.HasPrefix(key, dsContKey):
		group := strings.TrimPrefix(strings.TrimPrefix(key, dsContKey), "/")
		w, h, top, m := dsPageSize(group)
		title := "NEWS"
		switch group {
		case "Business":
			title = "BIZINNER"
		case "Rising Star":
			title = "RS"
		case "Lifestyle":
			title = "LS"
		}
		return printPage{Title: title, W: w, H: h, Top: top, Boxes: []printBox{{X: m, Y: top, W: w - 2*m, H: h - top - m, Kind: "flow"}}}, true
	case key == dsPhotosKey:
		w, h, top, m := dsPageSize("")
		p := printPage{Title: "IN PICTURES", W: w, H: h, Top: top}
		cw, gap := (w-2*m-22)/2, 22
		rows := dsPhotoCount / 2
		rh := (h - top - m - gap*(rows-1)) / rows
		for r := 0; r < rows; r++ {
			for c := 0; c < 2; c++ {
				x, y := m+c*(cw+gap), top+r*(rh+gap)
				p.Boxes = append(p.Boxes, printBox{X: x, Y: y, W: cw, H: rh, Kind: "photo", Pics: [][4]int{{x, y, cw, rh - 70}}})
			}
		}
		return p, true
	}
	p, ok := printPageByKey(key)
	return dsClean(p), ok
}

// dsClean leaves out of a Star's plan a story or IN BRIEF box that the text
// boxes set over it cover the most of (the frame of an IN BRIEF column drawn
// round two stories), or too small to hold a headline and some lines (a
// teaser of another page's story): it would have no room for a story's text.
func dsClean(p printPage) printPage {
	text := func(b printBox) bool { return b.Kind == "story" || b.Kind == "brief" || b.Kind == "jump" }
	var keep []printBox
	for i, b := range p.Boxes {
		if text(b) && !p.inMast(b) && (b.H < 150 || b.W*b.H < 40000) {
			continue
		}
		if text(b) {
			cov := 0
			for j, o := range p.Boxes {
				if i == j || !text(o) || o.W*o.H >= b.W*b.H {
					continue
				}
				w := min(b.X+b.W, o.X+o.W) - max(b.X, o.X)
				h := min(b.Y+b.H, o.Y+o.H) - max(b.Y, o.Y)
				if w > 0 && h > 0 {
					cov += w * h
				}
			}
			if cov*10 >= b.W*b.H*6 {
				continue
			}
		}
		keep = append(keep, b)
	}
	p.Boxes = keep
	return p
}

// startDSEditions makes each day's edition at midnight (Dhaka): half an hour
// before, the day's stories are read again as the site has them last; at
// midnight the last new ones are read and the edition is laid out, on the
// Star's latest plans of the weekday. When the Star's own plans of the day
// come (in the small hours, epbeta) it is laid out again on them. An edition
// missing (the computer was off at midnight) is made as soon as it is on.
func startDSEditions(db *gorm.DB, f *dsFetcher, editor *dsEditor, imgs *epImages) {
	plans := newPlanFetcher()
	refreshed, warmed := map[string]bool{}, map[string]bool{}
	go func() {
		time.Sleep(45 * time.Second)
		for {
			now := time.Now().In(dhaka)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
			plans.ensurePlan(ctx, db, now)
			date := now.Format("2006-01-02")
			if now.Hour() == 23 && now.Minute() >= 30 && !refreshed[date] {
				refreshed[date] = true
				start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, dhaka)
				f.mu.Lock()
				n, err := f.refreshLocked(ctx, start)
				f.mu.Unlock()
				log.Printf("[ds] the day's %d stories read again before midnight (%v)", n, err)
			}
			if why := dsEditionDue(db, date); why != "" {
				f.readNew(ctx)
				if n, err := buildDSEdition(ctx, db, now, editor); err != nil {
					log.Printf("[ds] edition %s (%s): %v", date, why, err)
				} else {
					log.Printf("[ds] edition %s laid out (%s): %d pages", date, why, n)
					warmed[date] = false
				}
			}
			// The edition's photos are made smaller before its readers come.
			if imgs != nil && !warmed[date] {
				if urls := dsEditionPhotos(db, date); len(urls) > 0 {
					warmed[date] = true
					imgs.warm(urls)
				}
			}
			cancel()
			time.Sleep(time.Minute)
		}
	}()
}

// dsEditionPhotos are the photos of the stories an edition prints.
func dsEditionPhotos(db *gorm.DB, date string) []string {
	var ed Edition
	if db.Table(dsEditionsTable).Where("date = ?", date).First(&ed).Error != nil {
		return nil
	}
	var pages []EditionPage
	if json.Unmarshal([]byte(ed.Pages), &pages) != nil {
		return nil
	}
	var ids []string
	for _, p := range pages {
		ids = append(ids, p.Stories...)
		ids = append(ids, p.Fillers...)
	}
	var urls []string
	if len(ids) > 0 {
		db.Model(&DSStory{}).Where("id IN ? AND photo <> ''", ids).Pluck("photo", &urls)
	}
	return urls
}

// dsEditionDue says why the day's edition is to be laid out ("" if not):
// it is missing, made by older rules, or made on another day's plans while
// the Star's own of the day are here now.
func dsEditionDue(db *gorm.DB, date string) string {
	var ed Edition
	if db.Table(dsEditionsTable).Where("date = ?", date).First(&ed).Error != nil {
		return "new"
	}
	if ed.Layout < dsEditionLayout {
		return "newer rules"
	}
	if hasPrintDay(date) && !onOwnPlans(ed) {
		return "the day's own page plans"
	}
	return ""
}

// buildDSEdition lays out the edition of day (Dhaka) from the stories the
// site published the day before, and keeps it; the AI editor (when there is
// one) sets the stories' unsure desks and chooses the front and back pages
// first, and reads the edition after.
func buildDSEdition(ctx context.Context, db *gorm.DB, day time.Time, editor *dsEditor) (int, error) {
	midnight := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, dhaka)
	var stories []DSStory
	db.Where("published_at >= ? AND published_at < ? AND chars > 0 AND desk <> ?", midnight.AddDate(0, 0, -1), midnight, deskVideo).
		Order("published_at").Find(&stories)
	if len(stories) < 8 {
		return 0, fmt.Errorf("only %d stories of %s read yet", len(stories), midnight.AddDate(0, 0, -1).Format("2 Jan"))
	}
	var older []DSStory
	db.Where("published_at < ? AND chars > 0 AND desk <> ?", midnight.AddDate(0, 0, -1), deskVideo).
		Order("published_at desc").Limit(400).Find(&older)
	urls := make([]string, 0, len(stories))
	for _, s := range stories {
		urls = append(urls, s.URL)
	}
	var rl []DSRank
	db.Where("url IN ?", urls).Find(&rl)
	ranks := map[string]DSRank{}
	for _, r := range rl {
		ranks[r.URL] = r
	}
	date := midnight.Format("2006-01-02")
	var picks dsPicks
	if editor != nil {
		nf, nb := dsFrontBack(day)
		picks = editor.prepare(ctx, date, stories, ranks, nf, nb)
	}
	pages := layoutDSEdition(stories, older, ranks, day, picks)
	if len(pages) == 0 {
		return 0, errors.New("no pages")
	}
	raw, err := json.Marshal(pages)
	if err != nil {
		return 0, err
	}
	ed := Edition{Date: date, Pages: string(raw), Layout: dsEditionLayout, CreatedAt: time.Now()}
	err = db.Table(dsEditionsTable).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "date"}}, DoUpdates: clause.AssignmentColumns([]string{"pages", "layout"})}).Create(&ed).Error
	if err == nil && editor != nil {
		editor.check(ctx, date, pages, stories, older)
	}
	return len(pages), err
}

// dsFrontBack is how many stories the front and back pages of day take.
func dsFrontBack(day time.Time) (int, int) {
	p := newDSPlans(day)
	nf, nb := 0, 0
	if fp := p.titled("Dhaka Edition", "FRONT"); len(fp) > 0 {
		nf = fp[0].page.capacity()
	}
	if bp := p.titled("Dhaka Edition", "BACK"); len(bp) > 0 {
		nb = bp[0].page.capacity()
	}
	return nf, nb
}
