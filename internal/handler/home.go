package handler

import (
	"sort"

	"github.com/google/uuid"

	"bangla-news-aggregator/internal/domain"
)

// The front page's sections (index.html), in the page's order: the category
// each is The Daily Star's for, the title it has there when it differs from
// the category's name, and how many stories its design shows.
type homeSlot struct {
	key   string
	title string
	n     int
}

var homeSlots = []homeSlot{
	{"sports", "", 5}, {"business", "", 5}, {"entertainment", "", 5}, {"lifestyle", "", 5},
	{"international", "বিশ্ব", 5}, {"analysis", "", 5}, {"opinion", "", 2},
	{"bangladesh", "সংবাদ", 8}, {"literature", "সংস্কৃতি", 12}, {"technology", "", 7},
	{"education", "", 10}, {"environment", "", 10},
}

func (s homeSlot) label() string {
	if s.title != "" {
		return s.title
	}
	return categoryLabel(s.key)
}

// HomeSection is a front page section as drawn: its title, the page it
// links to, and its stories.
type HomeSection struct {
	Title string
	Href  string
	S     []domain.Article
}

// homePoolSize is how many of a chosen category's newest stories the front
// page draws from.
const homePoolSize = 150

// thinPool: a chosen category with fewer stories than this has its named
// section's stories set aside before the opening stories are drawn.
const thinPool = 40

// frontPage is the front page's opening stories (index.html draws up to 17:
// twelve, then five under সর্বশেষ beside them) and the sections under them;
// newest are the page's stories as listed, newest first.
//
// With no choice of categories, or every category offered chosen, the
// opening stories are the newest and each section shows its own category's
// newest stories. With a choice, the opening stories are the chosen
// categories' newest in turn (so one with many stories, বাংলাদেশ, does not
// crowd out the others), then the newest of the rest; each category keeps
// back enough for its own section. The four columns at the top (The Daily
// Star's খেলা, বাণিজ্য, বিনোদন, জীবনযাপন) are the first four chosen
// categories, each under its own name, as The Daily Star shows its
// categories there. A chosen category's other section is in its own place
// (বাংলাদেশ's is সংবাদ), and the other places go to the chosen categories in turn,
// under the chosen category's name or one of its sub-sections' (ক্রিকেট,
// ফুটবল), each with stories not shown yet (a chosen category's own place
// too, when nothing of its own is left for it). No title is on the page
// twice: a place no title is left for is left out, and the stories no
// section has room for (twenty at most) are under আরও খবর at the end
// (sections["more"]).
func (h *PublicHandler) frontPage(t Topics, newest []domain.Article) ([]domain.Article, map[string]*HomeSection) {
	if !t.Any() || h.choosesEvery(t) {
		return newest, h.plainSections()
	}
	used := map[uuid.UUID]bool{}
	titles := map[string]bool{}
	feeds := make([]*homeFeed, 0, len(t.Keys))
	for i, k := range t.Keys {
		f := &homeFeed{key: k, pool: h.sectionPool(k, homePoolSize, false), used: used, titles: titles, keep: minBlockStories}
		for _, sp := range homeSlots {
			if sp.key == k {
				f.keep = sp.n
			}
		}
		if i < len(topColumns) && f.keep < topColumns[i].n {
			f.keep = topColumns[i].n
		}
		for i, sp := range categoryBlocks[k] {
			if i > 0 && sp.Title != "" {
				f.subs = append(f.subs, sp.Title)
			}
		}
		feeds = append(feeds, f)
	}
	// A category with few stories (সাহিত্য, বিশ্লেষণ: most lent by others)
	// has the stories of its section under its name set aside first, the
	// fewest first: else the opening stories, or a chosen category that lent
	// them, could leave it none, and the reader would not find it.
	thin := []*homeFeed{}
	for _, f := range feeds {
		if len(f.pool) < thinPool {
			thin = append(thin, f)
		}
	}
	sort.SliceStable(thin, func(i, j int) bool { return len(thin[i].pool) < len(thin[j].pool) })
	for _, f := range thin {
		f.mine = f.take(topColumns[0].n, 1, func(domain.Article) bool { return true })
		f.keep = 0 // (what it keeps back is set aside now; the rest may open the page)
	}
	lead := leadFor(feeds)
	sections := sectionsFor(feeds)
	for _, f := range feeds { // (set aside, never drawn: free again)
		for _, a := range f.mine {
			delete(f.used, a.ID)
		}
	}
	if more := moreFor(feeds, 20); len(more) > 0 {
		sections["more"] = &HomeSection{Title: "আরও খবর", Href: "/latest", S: more}
	}
	return lead, sections
}

// moreFor are up to n of the feeds' stories not shown yet, newest first.
func moreFor(feeds []*homeFeed, n int) []domain.Article {
	var out []domain.Article
	for _, f := range feeds {
		for _, a := range f.pool {
			if !f.used[a.ID] {
				f.used[a.ID] = true
				out = append(out, a)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].PublishedAt.After(out[j].PublishedAt) })
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// choosesEvery tells whether a choice holds every category offered (those
// with stories).
func (h *PublicHandler) choosesEvery(t Topics) bool {
	for k, n := range h.storyCounts() {
		if n > 0 && !t.Shows(k) {
			return false
		}
	}
	return true
}

// plainSections are the front page's sections with no choice: each its own
// category's newest stories.
func (h *PublicHandler) plainSections() map[string]*HomeSection {
	lists := map[string][]domain.Article{}
	for _, sp := range homeSlots {
		if list, _, err := h.articleUC.List(1, 14, sp.key, "published"); err == nil {
			lists[sp.key] = h.withPhotos(list, 0)
		}
	}
	// সংস্কৃতি and বিশ্লেষণ are thin in the outlets' feeds; like The Daily
	// Star's own সংস্কৃতি (arts, music, film), they take the stories the
	// front page has not shown yet: বিনোদন beyond its column, মতামত beyond
	// its box.
	lists["literature"] = topUp(lists["literature"], part(lists["entertainment"], 5, 14), 12)
	lists["analysis"] = topUp(lists["analysis"], part(lists["opinion"], 2, 14), 5)
	out := map[string]*HomeSection{}
	for _, sp := range homeSlots {
		if len(lists[sp.key]) > 0 {
			out[sp.key] = &HomeSection{Title: sp.label(), Href: "/?category=" + sp.key, S: lists[sp.key]}
		}
	}
	return out
}

// leadFor are a choice's opening stories: twelve, the chosen categories'
// newest in turn, then five, the newest of the rest (সর্বশেষ). None takes
// what a category keeps back for its own section.
func leadFor(feeds []*homeFeed) []domain.Article {
	left := make([]int, len(feeds)) // how many more the opening stories may take
	at := make([]int, len(feeds))
	for i, f := range feeds {
		left[i] = len(f.pool) - len(f.mine) - f.keep
	}
	var lead []domain.Article
	for moved := true; moved && len(lead) < 12; {
		moved = false
		for i, f := range feeds {
			for at[i] < len(f.pool) && f.used[f.pool[at[i]].ID] { // (shown, or set aside)
				at[i]++
			}
			if len(lead) >= 12 || left[i] <= 0 || at[i] >= len(f.pool) {
				continue
			}
			a := f.pool[at[i]]
			at[i]++
			moved = true
			f.used[a.ID] = true
			left[i]--
			lead = append(lead, a)
		}
	}
	for len(lead) < 17 {
		best := -1
		for i, f := range feeds {
			for at[i] < len(f.pool) && f.used[f.pool[at[i]].ID] {
				at[i]++
			}
			if left[i] > 0 && at[i] < len(f.pool) && (best < 0 || f.pool[at[i]].PublishedAt.After(feeds[best].pool[at[best]].PublishedAt)) {
				best = i
			}
		}
		if best < 0 {
			break
		}
		a := feeds[best].pool[at[best]]
		feeds[best].used[a.ID] = true
		left[best]--
		lead = append(lead, a)
	}
	return lead
}

// ownNamedPlace tells whether a place is one of the feeds' own, under its
// name there.
func ownNamedPlace(sp homeSlot, feeds []*homeFeed) bool {
	for _, f := range feeds {
		if sp.key == f.key && sp.label() == categoryLabel(f.key) {
			return true
		}
	}
	return false
}

// topColumns are the four columns at the top of the front page.
var topColumns = homeSlots[:4]

// sectionsFor are a choice's sections, from its categories' stories not
// shown yet.
func sectionsFor(feeds []*homeFeed) map[string]*HomeSection {
	out := map[string]*HomeSection{}
	byKey := map[string]*homeFeed{}
	for _, f := range feeds {
		byKey[f.key] = f
	}
	// The top columns: the chosen categories by name.
	for i, f := range feeds {
		if i == len(topColumns) {
			break
		}
		f.named = true
		title := categoryLabel(f.key)
		if s := f.own(topColumns[i].n); len(s) > 0 {
			f.titles[title] = true
			out[topColumns[i].key] = &HomeSection{Title: title, Href: "/?category=" + f.key, S: s}
		}
	}
	// Then every other chosen category under its name: in its own place if
	// that is free and has its name there, else in the first place free and
	// not such a place of a category still to come.
	for i, f := range feeds {
		if f.named {
			continue
		}
		f.named = true
		title := categoryLabel(f.key)
		if f.titles[title] {
			continue
		}
		at := -1
		for j, sp := range homeSlots {
			if out[sp.key] != nil {
				continue
			}
			if sp.key == f.key && sp.label() == title {
				at = j
				break
			}
			if at < 0 && !ownNamedPlace(sp, feeds[i+1:]) {
				at = j
			}
		}
		if at < 0 {
			continue
		}
		sp := homeSlots[at]
		if s := f.own(sp.n); len(s) > 0 {
			f.titles[title] = true
			out[sp.key] = &HomeSection{Title: title, Href: "/?category=" + f.key, S: s}
		}
	}
	// Then each chosen category's own place, under the title it has there.
	for _, sp := range homeSlots[len(topColumns):] {
		if f := byKey[sp.key]; f != nil && out[sp.key] == nil && !f.titles[sp.label()] {
			s := f.take(sp.n, 1, func(domain.Article) bool { return true })
			if sp.label() == categoryLabel(f.key) {
				s = f.own(sp.n)
			}
			if len(s) > 0 {
				f.named = f.named || sp.label() == categoryLabel(f.key)
				f.titles[sp.label()] = true
				out[sp.key] = &HomeSection{Title: sp.label(), Href: "/?category=" + sp.key, S: s}
			}
		}
	}
	// The other places in turn, a category not under its name yet first.
	next := 0
	for _, sp := range homeSlots {
		if out[sp.key] != nil {
			continue
		}
		var sec *HomeSection
		for _, f := range feeds {
			if !f.named {
				sec = f.section(sp.n)
				break
			}
		}
		for tries := 0; sec == nil && tries < len(feeds); tries++ {
			sec = feeds[next%len(feeds)].section(sp.n)
			next++
		}
		if sec != nil {
			out[sp.key] = sec
		}
	}
	return out
}

// homeFeed is a chosen category giving the front page its stories.
type homeFeed struct {
	key    string
	pool   []domain.Article // newest first
	subs   []string         // its sub-sections' titles not used yet
	named  bool             // a section under its own name is drawn
	mine   []domain.Article // set aside for its section under its name
	keep   int              // how many it keeps back from the opening stories for its own section
	used   map[uuid.UUID]bool
	titles map[string]bool // the page's titles so far
}

// take is up to n of the feed's stories not shown yet that ok accepts, and
// marks them shown; none when fewer than least are there.
func (f *homeFeed) take(n, least int, ok func(domain.Article) bool) []domain.Article {
	var out []domain.Article
	for _, a := range f.pool {
		if len(out) >= n {
			break
		}
		if !f.used[a.ID] && ok(a) {
			out = append(out, a)
		}
	}
	if len(out) < least {
		return nil
	}
	for _, a := range out {
		f.used[a.ID] = true
	}
	return out
}

// own is the feed's n stories for its section under its name: those set
// aside for it first (any beyond n back to the pool), then the next not
// shown yet.
func (f *homeFeed) own(n int) []domain.Article {
	s := f.mine
	f.mine = nil
	for len(s) > n {
		delete(f.used, s[len(s)-1].ID)
		s = s[:len(s)-1]
	}
	return append(s, f.take(n-len(s), 0, func(domain.Article) bool { return true })...)
}

// section is the feed's next section of n stories: under the category's
// own name first, if none is drawn yet; then under its sub-sections' names,
// each with the stories whose headline has its words (at least three, or n
// when less);
// none under a title the page has already.
func (f *homeFeed) section(n int) *HomeSection {
	href := "/?category=" + f.key
	if !f.named {
		f.named = true
		if title := categoryLabel(f.key); !f.titles[title] {
			if s := f.own(n); len(s) > 0 {
				f.titles[title] = true
				return &HomeSection{Title: title, Href: href, S: s}
			}
		}
	}
	least := 3
	if n < least {
		least = n
	}
	for len(f.subs) > 0 {
		title := f.subs[0]
		f.subs = f.subs[1:]
		var match func(domain.Article) bool
		if isCatchAll(title) {
			others := f.allSubs(title)
			match = func(a domain.Article) bool { return !wantedLater(a, others) }
			if title == "অন্যান্য" { // (বিনোদন's, জীবনযাপন's: say whose)
				title += " " + categoryLabel(f.key)
			}
		} else if len(subsectionKeywords[title]) > 0 {
			// (on the front page, by the headline: a word only in the summary
			// put a hostage story under রাজনীতি; and where it fits best)
			specs, t := categoryBlocks[f.key], title
			match = func(a domain.Article) bool { return bestSub(a, specs) == t }
		} else {
			continue
		}
		if f.titles[title] {
			continue
		}
		if s := f.take(n, least, match); s != nil {
			f.titles[title] = true
			return &HomeSection{Title: title, Href: href, S: s}
		}
	}
	return nil
}

// allSubs are the category's sub-sections but the one titled skip.
func (f *homeFeed) allSubs(skip string) []BlockSpec {
	var out []BlockSpec
	for i, sp := range categoryBlocks[f.key] {
		if i > 0 && sp.Title != skip {
			out = append(out, sp)
		}
	}
	return out
}
