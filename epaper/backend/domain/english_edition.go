package domain

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	endomain "bangla-news-aggregator/english/backend/domain"
)

func in(a endomain.Article, section string, subs ...string) bool {
	if a.Section != section {
		return false
	}
	if len(subs) == 0 {
		return true
	}
	for _, s := range subs {
		if a.Sub == s {
			return true
		}
	}
	return false
}

// homeNews is a news page's fare: anything from the news desk but the world.
func homeNews(a endomain.Article) bool {
	return (a.Section == "news" && a.Sub != "world") || a.Section == "youth"
}

// notSupplement: the Back page takes anything the supplements will not.
func notSupplement(a endomain.Article) bool {
	return a.Section != "business" && a.Section != "lifestyle"
}

// printWeight orders a page's stories for print: whole stories first, then
// those with a summary, then a bare headline.
func PrintWeight(a endomain.Article) int {
	switch {
	case !a.Brief():
		return 2
	case strings.TrimSpace(a.Summary) != "":
		return 1
	}
	return 0
}

// pageName gives editions laid out before the pages were renamed the
// paper's names ("Front Page" is "Front", "World" is "International").
func PageName(name string) string {
	switch name {
	case "Front Page":
		return "Front"
	case "Nation":
		return "News"
	case "World":
		return "International"
	case "Sports":
		return "Sport"
	case "Op-Ed":
		return "Opinion"
	case "Arts & Entertainment":
		return "Art&Ent"
	case "Back Page":
		return "Back"
	}
	return name
}

// leadScore orders the front page: rewritten national news first.
func leadScore(a endomain.Article) int {
	s := 0
	if a.Rewritten {
		s += 4
	}
	if a.Section == "news" && a.Sub != "world" {
		s += 2
	}
	if a.Sub == "politics" || a.Sub == "governance" {
		s++
	}
	return s
}

// layoutEdition places stories (newest first) on the pages of the Star's
// paper of day (its Dhaka Edition, then its supplements), each piece of news
// once: when two outlets carry the same story, the fuller one is printed.
// Every page of the paper is printed while there is news for it:
//
//  1. each page takes its own kind of news, as many as it has places: the
//     front page first (the day's lead), then the supplements' pages (their
//     news is theirs alone), then the Dhaka Edition's pages in order;
//  2. a page with places left takes any news of its edition;
//  3. a page still without a story takes whatever of the day is left;
//  4. a page holding less text than its boxes hold takes more stories, as
//     spares set under a story too short for its box. The day's news is
//     shared out: the page shortest of its text takes the next story, of
//     its own kind or its edition's news while there is any; then, so no
//     page is left with gaps (a supplement's own news runs short first),
//     whatever of the day is left.
func LayoutEdition(stories []endomain.Article, day time.Time) []EditionPage {
	stories = DropRepeats(stories)
	used := map[string]bool{}
	pd := printDayFor(day)
	type slot struct {
		page  EditionPage
		fill  pageFill
		front bool
	}
	var slots []*slot
	for ei, e := range pd.Eds {
		group, ok := EdGroup(e.Name)
		if !ok {
			continue
		}
		for _, lp := range e.Pages {
			max := lp.capacity()
			if max == 0 { // a page of advertisements
				continue
			}
			plan := planForTitle(group, lp.Title)
			need := lp.textNeed() * 9 / 10
			slots = append(slots, &slot{
				page:  EditionPage{Name: plan.name, Group: group, Layout: layoutKey(pd, ei, lp.No)},
				fill:  pageFill{plan: plan, group: group, max: max, need: need, short: need},
				front: group == "" && lp.Title == "FRONT",
			})
		}
	}
	add := func(s *slot, a endomain.Article) bool {
		if used[a.ID.String()] {
			return false
		}
		used[a.ID.String()] = true
		s.page.Stories = append(s.page.Stories, a.ID.String())
		s.fill.short -= textLen(a)
		return true
	}
	upTo := func(s *slot, n int, match func(endomain.Article) bool, lead bool) {
		if match == nil {
			return
		}
		for _, a := range pickStories(stories, used, match, lead) {
			if len(s.page.Stories) >= n {
				return
			}
			add(s, a)
		}
	}
	// 1.
	var order []*slot
	for _, pass := range []func(*slot) bool{
		func(s *slot) bool { return s.front },
		func(s *slot) bool { return s.fill.group != "" },
		func(s *slot) bool { return !s.front && s.fill.group == "" },
	} {
		for _, s := range slots {
			if pass(s) {
				order = append(order, s)
			}
		}
	}
	for _, s := range order {
		upTo(s, s.fill.max, s.fill.plan.Match, s.front)
		upTo(s, s.fill.max, s.fill.plan.loose, false)
	}
	// 2.
	for _, s := range order {
		upTo(s, s.fill.max, s.fill.any(), false)
	}
	// 3. (the country's news first, then any)
	for _, s := range slots {
		if len(s.page.Stories) == 0 {
			upTo(s, s.fill.max, homeNews, false)
			upTo(s, s.fill.max, endomain.NotOpinion, false)
		}
	}
	// 4.
	share := func(kinds func(*slot) []func(endomain.Article) bool) {
		done := map[*slot]bool{} // nothing of these kinds is left for it
		for {
			var best *slot // the page shortest of its text, for its size
			for _, s := range slots {
				if done[s] || s.fill.short <= 0 || len(s.page.Stories) >= s.fill.max+maxSpares {
					continue
				}
				if best == nil || s.fill.short*best.fill.need > best.fill.short*s.fill.need {
					best = s
				}
			}
			if best == nil {
				return
			}
			done[best] = true
			for _, match := range kinds(best) {
				if match == nil {
					continue
				}
				if c := pickStories(stories, used, match, false); len(c) > 0 {
					add(best, c[0])
					delete(done, best)
					break
				}
			}
		}
	}
	share(func(s *slot) []func(endomain.Article) bool {
		return []func(endomain.Article) bool{s.fill.plan.Match, s.fill.plan.loose, s.fill.any()}
	})
	share(func(*slot) []func(endomain.Article) bool {
		return []func(endomain.Article) bool{homeNews, endomain.NotOpinion}
	})
	// Only a page nothing at all was left for is not printed.
	var out []EditionPage
	for _, s := range slots {
		if len(s.page.Stories) > 0 {
			s.page.No = len(out) + 1
			out = append(out, s.page)
		}
	}
	return out
}

// pageFill is how much text a page's boxes hold (need) and how much of it
// its stories still lack (short), and how many places it has.
type pageFill struct {
	plan  titlePlan
	group string
	max   int
	need  int
	short int
}

// maxSpares is the most stories a page takes beyond its places.
const maxSpares = 12

// any is the news any page of an edition may take: the supplement's own, or
// for the Dhaka Edition anything but the supplements' and the opinion pages'.
func (f pageFill) any() func(endomain.Article) bool {
	switch f.group {
	case "Business":
		return func(a endomain.Article) bool { return in(a, "business") }
	case "Lifestyle":
		return func(a endomain.Article) bool { return in(a, "lifestyle") || in(a, "culture") }
	case "Campus", "Rising Star":
		return func(a endomain.Article) bool {
			return in(a, "youth") || in(a, "news", "education") || in(a, "news", "technology")
		}
	case "":
		return notSupplementOrOpinion
	}
	return nil
}

// pickStories is the stories not yet placed that match, the front page's
// main national news first, else whole stories before bare headlines;
// equal ones keep newest first.
func pickStories(stories []endomain.Article, used map[string]bool, match func(endomain.Article) bool, front bool) []endomain.Article {
	cands := []endomain.Article{}
	for _, a := range stories {
		if !used[a.ID.String()] && match(a) {
			cands = append(cands, a)
		}
	}
	score := PrintWeight
	if front {
		score = leadScore
	}
	sort.SliceStable(cands, func(i, j int) bool { return score(cands[i]) > score(cands[j]) })
	return cands
}

// dropRepeats keeps one story of each piece of news (by its headline's
// words), preferring one with its full text; the order is kept.
func DropRepeats(stories []endomain.Article) []endomain.Article {
	words := make([]map[string]bool, len(stories))
	for i, a := range stories {
		words[i] = HeadWords(a.Title)
	}
	drop := map[int]bool{}
	for i := range stories {
		for j := i + 1; j < len(stories); j++ {
			if drop[i] || drop[j] || !sameNews(words[i], words[j]) {
				continue
			}
			if stories[i].Brief() && !stories[j].Brief() {
				drop[i] = true
			} else {
				drop[j] = true
			}
		}
	}
	out := make([]endomain.Article, 0, len(stories))
	for i, a := range stories {
		if !drop[i] {
			out = append(out, a)
		}
	}
	return out
}

var notHeadWords = map[string]bool{"the": true, "and": true, "for": true, "with": true, "from": true, "over": true, "after": true, "into": true, "says": true, "said": true, "amid": true, "are": true, "was": true, "has": true, "have": true, "its": true, "his": true, "her": true, "their": true, "this": true, "that": true, "will": true, "not": true, "but": true}

func HeadWords(title string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}) {
		if (len(w) >= 3 || w[0] >= '0' && w[0] <= '9') && !notHeadWords[w] {
			out[w] = true
		}
	}
	return out
}

// sameNews: two headlines share most of their words (at least four), or all.
func sameNews(a, b map[string]bool) bool {
	small, big := a, b
	if len(b) < len(a) {
		small, big = b, a
	}
	if len(small) == 0 {
		return false
	}
	common := 0
	for w := range small {
		if big[w] {
			common++
		}
	}
	if common == len(a) && common == len(b) {
		return true
	}
	return common >= 4 && (float64(common) >= 0.75*float64(len(small)) || float64(common) >= 0.6*float64(len(a)+len(b)-common))
}

// editionLayout is the version of the layout rules. An edition made with
// older rules is laid out again from the same day's stories. 7: the Star's
// page plans again (5, taken out as 6 on 2026-11-19), now of the very day's
// paper, the boxes stretched over its advertisements' space. 8: every page
// of the paper printed. 9: pages take their places before any page its
// spares, so a supplement's pages are not left without news. 10: a box holds
// what its size holds, and the pages short of text share out the day's news,
// a supplement's too once its own runs out; a box in a page's nameplate band
// (the Sport page's) takes no story.
const EditionLayout = 10

// onOwnPlans reports whether an edition was set on the Star's paper of its
// own date.
func OnOwnPlans(ed Edition) bool {
	var pages []EditionPage
	if json.Unmarshal([]byte(ed.Pages), &pages) != nil || len(pages) == 0 {
		return false
	}
	return strings.HasPrefix(pages[0].Layout, ed.Date+"/")
}

// minEditionStories: below this the night's run waits for more news.
const MinEditionStories = 8

// firstEditionStories: a new portal with no stories from the day before waits
// for this many before laying out its first edition.
const FirstEditionStories = 20

// planFor finds a printed page's plan by its supplement and name.
func PlanFor(group, name string) (titlePlan, bool) {
	name = PageName(name)
	for _, t := range []string{"FRONT", "NEWS", "CITY", "INTERNATIONAL", "EDITORIAL", "OPINION", "ART&ENT", "SPORT", "BACK",
		"LAW", "HEALTH", "LITERATURE", "BUSINESS", "ROUNDTABLE", "BIZFRONT", "BIZINNER", "BIZBACK", "LS", "CAMPUS"} {
		if p := planForTitle(group, t); p.name == name {
			return p, true
		}
	}
	return titlePlan{}, false
}

func Repeats(a endomain.Article, heads []map[string]bool) bool {
	w := HeadWords(a.Title)
	for _, h := range heads {
		if sameNews(w, h) {
			return true
		}
	}
	return false
}

// fullEditionStories: an edition with fewer stories than this was laid out
// from a new portal's first news and is made again as more arrives.
const FullEditionStories = 40

// storiesIn counts the stories of an edition.
func StoriesIn(ed Edition) int {
	var pages []EditionPage
	if json.Unmarshal([]byte(ed.Pages), &pages) != nil {
		return 0
	}
	n := 0
	for _, p := range pages {
		n += len(p.Stories)
	}
	return n
}

// banglaDate is the Bangla calendar date printed on the paper's dateline
// ("Agrahayan 2, 1433 BS"), by Bangladesh's revised calendar: the year starts
// on 14 April; the first six months have 31 days, Falgun 29 (30 in a leap
// year) and the rest 30.
func BanglaDate(t time.Time) string {
	months := []string{"Boishakh", "Joishtho", "Asharh", "Srabon", "Bhadro", "Ashwin", "Kartik", "Agrahayan", "Poush", "Magh", "Falgun", "Chaitra"}
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	start := time.Date(t.Year(), 4, 14, 0, 0, 0, 0, time.UTC)
	if d.Before(start) {
		start = time.Date(t.Year()-1, 4, 14, 0, 0, 0, 0, time.UTC)
	}
	year := start.Year() - 593
	leap := func(y int) bool { return y%4 == 0 && (y%100 != 0 || y%400 == 0) }
	falgun := 29
	if leap(start.Year() + 1) {
		falgun = 30
	}
	lengths := []int{31, 31, 31, 31, 31, 31, 30, 30, 30, 30, falgun, 30}
	day := int(d.Sub(start).Hours() / 24)
	for i, n := range lengths {
		if day < n {
			return fmt.Sprintf("%s %d, %d BS", months[i], day+1, year)
		}
		day -= n
	}
	return ""
}
