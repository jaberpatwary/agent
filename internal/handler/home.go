package handler

import (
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

// frontSections fills the front page's sections under its opening stories
// (lead).
//
// With no choice of categories, each section shows its own category's
// newest stories. With a choice, the page keeps every section: a chosen
// category's in its own place, and the others given to the chosen
// categories in turn, under the chosen category's name or one of its
// sub-sections' (ক্রিকেট, ফুটবল), each with stories not shown yet (a chosen
// category's own place too, when the opening stories took all of its). A
// section nothing is left for is left out; every category chosen is no
// choice here.
func (h *PublicHandler) frontSections(t Topics, lead []domain.Article) map[string]*HomeSection {
	out := map[string]*HomeSection{}
	if !t.Any() || len(t.Keys) == len(topicOrder) { // (every category chosen: the page as it is)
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
		for _, sp := range homeSlots {
			if len(lists[sp.key]) > 0 {
				out[sp.key] = &HomeSection{Title: sp.label(), Href: "/?category=" + sp.key, S: lists[sp.key]}
			}
		}
		return out
	}

	used := map[uuid.UUID]bool{}
	for _, a := range lead {
		used[a.ID] = true
	}
	feeds := make([]*homeFeed, 0, len(t.Keys))
	byKey := map[string]*homeFeed{}
	for _, k := range t.Keys {
		f := &homeFeed{key: k, pool: h.categoryPoolN(k, homePoolSize), used: used}
		for i, sp := range categoryBlocks[k] {
			if i > 0 && sp.Title != "" {
				f.subs = append(f.subs, sp.Title)
			}
		}
		feeds = append(feeds, f)
		byKey[k] = f
	}
	for _, sp := range homeSlots {
		if f := byKey[sp.key]; f != nil {
			f.named = true
			if s := f.take(sp.n, 1, func(domain.Article) bool { return true }); len(s) > 0 {
				out[sp.key] = &HomeSection{Title: sp.label(), Href: "/?category=" + sp.key, S: s}
			}
		}
	}
	next := 0
	for _, sp := range homeSlots {
		if out[sp.key] != nil {
			continue
		}
		for tries := 0; tries < len(feeds); tries++ {
			f := feeds[next%len(feeds)]
			next++
			if sec := f.section(sp.n); sec != nil {
				out[sp.key] = sec
				break
			}
		}
	}
	return out
}

// homeFeed is a chosen category giving the front page its stories.
type homeFeed struct {
	key   string
	pool  []domain.Article // newest first
	subs  []string         // its sub-sections' titles not used yet
	named bool             // a section under its own name is drawn
	used  map[uuid.UUID]bool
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

// section is the feed's next section of n stories: under the category's
// own name first, if none is drawn yet; then under its sub-sections' names,
// each with the stories its keywords find (at least three, or n when less);
// then under its name again, with its newest stories not shown yet.
func (f *homeFeed) section(n int) *HomeSection {
	href := "/?category=" + f.key
	any := func(domain.Article) bool { return true }
	if !f.named {
		f.named = true
		if s := f.take(n, 1, any); len(s) > 0 {
			return &HomeSection{Title: categoryLabel(f.key), Href: href, S: s}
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
		} else if words := subsectionKeywords[title]; len(words) > 0 {
			match = func(a domain.Article) bool { return score(a, words) > 0 }
		} else {
			continue
		}
		if s := f.take(n, least, match); s != nil {
			return &HomeSection{Title: title, Href: href, S: s}
		}
	}
	if s := f.take(n, 1, any); len(s) > 0 {
		return &HomeSection{Title: categoryLabel(f.key), Href: href, S: s}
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
