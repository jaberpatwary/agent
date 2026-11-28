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

// dsEditionLayout is the version of these rules.
const dsEditionLayout = 1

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
				out = append(out, planRef{layoutKey(d, ei, pg.No), pg})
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
					out = append(out, planRef{layoutKey(d, ei, pg.No), pg})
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
		if p == "" {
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

var creditRe = regexp.MustCompile(`(?i)\b(photos?|visual|illustration|image|graphics?|file photo|file visual)\s*:.*$|(?i)\bfile photo\b.*$`)

// photoCredit is the credit a photo's caption ends with, as the paper prints
// it ("PHOTO: RAJIB RAIHAN"); "" when the caption gives none.
func photoCredit(a Article) string {
	if !a.FromDS {
		return "PHOTO: COLLECTED"
	}
	return strings.ToUpper(strings.TrimSpace(creditRe.FindString(a.PhotoCaption)))
}

// photoCaption is a photo's caption without its credit; a story's first
// sentence when its photo has none.
func photoCaption(a Article) string {
	if a.FromDS {
		if c := strings.TrimSpace(creditRe.ReplaceAllString(a.PhotoCaption, "")); c != "" {
			return c
		}
	}
	return caption(a)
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

func (b *dsBuilder) take(desks []string, n int) []DSStory {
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

// deskPages sets a desk's stories on as many pages as they need: each page
// takes the next stories while their text is about what its boxes hold
// (and a few more, set under stories too short for their boxes).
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
		var take []DSStory
		sum := 0
		for len(list) > 0 && len(take) < cp+3 {
			s := list[0]
			if len(take) > 0 && sum+s.Chars > room*13/10 {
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
// stories, dated; or, with none at all, the desk's page, empty.
func (b *dsBuilder) olderPage(desk, group string, plans []planRef) []EditionPage {
	if len(plans) == 0 {
		return nil
	}
	pr := plans[0]
	var take []DSStory
	sum := 0
	for _, s := range b.older[desk] {
		if len(take) >= pr.page.capacity() || (len(take) > 0 && sum+s.Chars > pr.page.textNeed()*13/10) {
			break
		}
		take = append(take, s)
		sum += s.Chars
	}
	p := dsPage(desk, group, pr, take)
	p.Older = true
	return []EditionPage{p}
}

// overflow is about how much of a page's text its boxes will not hold.
func dsOverflow(p EditionPage, chars map[string]int, planOf func(string) (printPage, bool)) int {
	pg, ok := planOf(p.Layout)
	if !ok || p.Desk == deskPhoto { // the photo page prints photographs, not text
		return 0
	}
	sum := 0
	for _, id := range p.Stories {
		sum += chars[id]
	}
	return max(0, sum-pg.textNeed()*9/10)
}

// layoutDSEdition lays out the edition of day from its stories (the day
// before's), the desks' older stories and the home page's ranks.
func layoutDSEdition(stories, older []DSStory, ranks map[string]DSRank, day time.Time) []EditionPage {
	b := &dsBuilder{plans: newDSPlans(day), byDesk: map[string][]DSStory{}, older: map[string][]DSStory{}}
	chars := map[string]int{}
	for _, s := range stories {
		if s.Chars <= 0 || s.Desk == deskVideo {
			continue
		}
		s.score = dsScore(s, ranks)
		b.byDesk[s.Desk] = append(b.byDesk[s.Desk], s)
		chars[s.ID.String()] = s.Chars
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
		if s.Chars > 0 && s.Desk != deskVideo {
			b.older[s.Desk] = append(b.older[s.Desk], s)
			chars[s.ID.String()] = s.Chars
		}
	}
	dhaka := "Dhaka Edition"
	first := func(t string) []planRef { return b.plans.titled(dhaka, t) }
	news := first("NEWS")

	// The front page: the day's top stories, the lead first; the back page:
	// the next.
	var front, back []EditionPage
	if fp := first("FRONT"); len(fp) > 0 {
		top := b.take([]string{deskNational, deskCity, deskDistrict, deskBusiness, deskWorld}, fp[0].page.capacity())
		front = append(front, dsPage("front", "", fp[0], top))
	}
	if bp := first("BACK"); len(bp) > 0 {
		top := b.take([]string{deskNational, deskCity, deskDistrict, deskWorld, deskTech}, bp[0].page.capacity())
		back = append(back, dsPage("back", "", bp[0], top))
	}
	// Each desk's pages, in the paper's order.
	pagesOf := func(desk, group, edition string, plans []planRef) []EditionPage {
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
	nat := pagesOf(deskNational, "", dhaka, natPlans)
	var natFirst, natRest []EditionPage
	if len(nat) > 0 {
		natFirst, natRest = nat[:1], nat[1:]
	}
	city := pagesOf(deskCity, "", dhaka, first("CITY"))
	dist := pagesOf(deskDistrict, "", dhaka, append(append([]planRef{}, district...), news...))
	world := pagesOf(deskWorld, "", dhaka, first("INTERNATIONAL"))
	// The editorial page: the editorials, then the op-eds it has room for.
	var editorial []EditionPage
	if ep := first("EDITORIAL"); len(ep) > 0 {
		eds := b.byDesk[deskEditorial]
		b.byDesk[deskEditorial] = nil
		room := ep[0].page.capacity() - len(eds)
		if room > 0 {
			eds = append(eds, b.take([]string{deskOpinion}, room)...)
		}
		if len(eds) > 0 {
			editorial = append(editorial, dsPage(deskEditorial, "", ep[0], eds))
		} else {
			editorial = b.olderPage(deskEditorial, "", ep)
		}
	}
	opinion := pagesOf(deskOpinion, "", dhaka, first("OPINION"))
	arts := pagesOf(deskArts, "", dhaka, append(first("ART&ENT"), first("SHOWBIZ")...))
	var weekly []EditionPage
	for _, d := range dsWeeklyDesks {
		if d == deskPhoto {
			weekly = append(weekly, b.photoPage())
			continue
		}
		var plans []planRef
		for _, t := range dsDeskTitles[d] {
			plans = append(plans, b.plans.titled(dhaka, t)...)
		}
		if d == deskTech {
			plans = news
		}
		weekly = append(weekly, pagesOf(d, "", dhaka, plans)...)
	}
	sport := pagesOf(deskSports, "", dhaka, first("SPORT"))

	// The continuation pages: the front page's after it, the rest's before
	// the Sport page; each supplement's at its end.
	room := dsContRoom("")
	planOf := dsPlanByKey
	frontOver := 0
	for _, p := range front {
		frontOver += dsOverflow(p, chars, planOf)
	}
	inside := 0
	for _, list := range [][]EditionPage{natFirst, city, dist, world, editorial, opinion, arts, natRest, weekly, sport, back} {
		for _, p := range list {
			inside += dsOverflow(p, chars, planOf)
		}
	}
	var out []EditionPage
	out = append(out, front...)
	out = append(out, dsContPages("", frontOver, room)...)
	for _, list := range [][]EditionPage{natFirst, city, dist, world, editorial, opinion, arts, natRest, weekly} {
		out = append(out, list...)
	}
	out = append(out, dsContPages("", inside, room)...)
	out = append(out, sport...)
	out = append(out, back...)

	for _, sp := range dsSupplements {
		plans := b.plans.edition(sp.edition)
		if sp.desk == deskYouth {
			plans = append(plans, b.plans.edition("Campus")...)
		}
		pages := pagesOf(sp.desk, sp.group, sp.edition, plans)
		over := 0
		for i := range pages {
			pages[i].Group = sp.group
			over += dsOverflow(pages[i], chars, planOf)
		}
		out = append(out, pages...)
		out = append(out, dsContPages(sp.group, over, dsContRoom(sp.group))...)
	}
	for i := range out {
		out[i].No = i + 1
	}
	return out
}

// photoPage is the Photo desk's page: the day's photographs, the most
// counted stories' first, each with its caption.
func (b *dsBuilder) photoPage() EditionPage {
	p := EditionPage{Name: dsPageTitle(deskPhoto, ""), Title: dsPageTitle(deskPhoto, ""), Layout: dsPhotosKey, Desk: deskPhoto, Stories: []string{}}
	for i, s := range b.photos {
		if i >= dsPhotoCount {
			break
		}
		p.Stories = append(p.Stories, s.ID.String())
	}
	return p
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

func dsContRoom(group string) int {
	w, h, top, m := dsPageSize(group)
	return int(float64((w-2*m)*(h-top-m)) * textPerArea * 0.85)
}

// dsContPages are the continuation pages a group needs for about over
// characters, a quarter more to spare.
func dsContPages(group string, over, room int) []EditionPage {
	if over <= 0 || room <= 0 {
		return nil
	}
	n := int(math.Ceil(float64(over) * 1.25 / float64(room)))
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
	return printPageByKey(key)
}

// startDSEditions makes each day's edition at midnight (Dhaka): half an hour
// before, the day's stories are read again as the site has them last; at
// midnight the last new ones are read and the edition is laid out, on the
// Star's latest plans of the weekday. When the Star's own plans of the day
// come (in the small hours, epbeta) it is laid out again on them. An edition
// missing (the computer was off at midnight) is made as soon as it is on.
func startDSEditions(db *gorm.DB, f *dsFetcher) {
	plans := newPlanFetcher()
	refreshed := map[string]bool{}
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
				if n, err := buildDSEdition(db, now); err != nil {
					log.Printf("[ds] edition %s (%s): %v", date, why, err)
				} else {
					log.Printf("[ds] edition %s laid out (%s): %d pages", date, why, n)
				}
			}
			cancel()
			time.Sleep(time.Minute)
		}
	}()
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
// site published the day before, and keeps it.
func buildDSEdition(db *gorm.DB, day time.Time) (int, error) {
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
	pages := layoutDSEdition(stories, older, ranks, day)
	if len(pages) == 0 {
		return 0, errors.New("no pages")
	}
	raw, err := json.Marshal(pages)
	if err != nil {
		return 0, err
	}
	ed := Edition{Date: midnight.Format("2006-01-02"), Pages: string(raw), Layout: dsEditionLayout, CreatedAt: time.Now()}
	err = db.Table(dsEditionsTable).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "date"}}, DoUpdates: clause.AssignmentColumns([]string{"pages", "layout"})}).Create(&ed).Error
	return len(pages), err
}
