package handler

import (
	"sort"
	"strings"

	"bangla-news-aggregator/internal/domain"
)

// A category page of The Daily Star is a run of blocks, each one a
// sub-section (রাজনীতি, অপরাধ ও বিচার, ক্রিকেট…) with its own layout.
// categoryBlocks (blocks_gen.go, made from The Daily Star's pages) lists them;
// the portal has no sub-categories, so a story goes to the block whose
// keywords it matches.

// BlockSpec is one block of a category page.
type BlockSpec struct {
	Key    string // the template that draws it (blocks.html)
	Title  string // the sub-section's name; empty for the opening block
	Layout int    // The Daily Star's layout number
	Cards  int    // how many stories its layout holds
}

// Block is a block filled with stories.
type Block struct {
	Key    string
	Title  string
	Layout int // The Daily Star's layout number
	Href   string
	S      []domain.Article
}

// subsectionKeywords decide which block a story belongs to. A block that is
// not listed here and is not a catch-all gets no stories.
var subsectionKeywords = map[string][]string{
	// (Not words every story has: "দল" is a football team's too, "নিহত" and
	// "মৃত্যু" a measles death's; a story that fits two goes where it fits
	// best, see bestSub.)
	"রাজনীতি":               {"রাজনীতি", "রাজনৈতিক", "বিএনপি", "আওয়ামী", "জামায়াত", "এনসিপি", "ছাত্রদল", "যুবদল", "ছাত্রলীগ", "সংসদ", "নির্বাচন", "প্রধানমন্ত্রী", "ভোট", "এমপি", "আন্দোলন", "জাতীয় পার্টি", "হরতাল", "সমাবেশ"},
	"অপরাধ ও বিচার":         {"হত্যা", "খুন", "গ্রেপ্তার", "গ্রেফতার", "আটক", "মামলা", "আদালত", "হাইকোর্ট", "রায়", "পুলিশ", "ধর্ষণ", "ডাকাতি", "ছিনতাই", "মাদক", "চাঁদাবাজি", "কারাগার", "দণ্ড", "মৃত্যুদণ্ড", "কারাদণ্ড", "যাবজ্জীবন", "র‍্যাব", "সন্ত্রাস", "অভিযুক্ত", "জামিন", "যৌন", "নির্যাতন", "প্রতারণা", "অপহরণ"},
	"দুর্ঘটনা ও অগ্নিকাণ্ড": {"দুর্ঘটনা", "আগুন", "অগ্নিকাণ্ড", "দগ্ধ", "সড়ক", "ধাক্কা", "ডুবে", "নৌকাডুবি", "বজ্রপাত", "বিস্ফোরণ", "বিদ্যুৎস্পৃষ্ট", "ধস", "ট্রেন", "লঞ্চ", "ট্রলার", "বাস", "ট্রাক", "মোটরসাইকেল"},
	"বিচিত্র":               {"বিচিত্র", "অদ্ভুত", "রেকর্ড", "বিরল", "চমক", "অবাক", "ভাইরাল", "আশ্চর্য", "মজার", "কাণ্ড"},

	"এশিয়া": {"ভারত", "পাকিস্তান", "চীন", "জাপান", "শ্রীলঙ্কা", "নেপাল", "মিয়ানমার", "আফগানিস্তান", "ইরান", "ইসরায়েল", "ফিলিস্তিন", "গাজা", "সৌদি", "এশিয়া", "থাইল্যান্ড", "ইন্দোনেশিয়া", "ভুটান", "মালদ্বীপ", "কোরিয়া", "তুরস্ক", "লেবানন", "সিরিয়া", "ইরাক", "ইয়েমেন", "দিল্লি", "মুম্বাই", "কাশ্মীর"},
	"বিশ্ব":  {"যুক্তরাষ্ট্র", "মার্কিন", "ট্রাম্প", "রাশিয়া", "ইউক্রেন", "ইউরোপ", "ব্রিটেন", "ফ্রান্স", "জার্মানি", "আফ্রিকা", "কানাডা", "অস্ট্রেলিয়া", "জাতিসংঘ", "নেটো", "বিশ্ব", "ইতালি", "স্পেন", "ব্রাজিল", "আর্জেন্টিনা", "নিউ ইয়র্ক", "লন্ডন", "আমেরিকা", "প্যারিস", "ওয়াশিংটন", "মেক্সিকো"},

	"অভিমত":      {"অভিমত", "মতামত", "ভাবনা", "প্রসঙ্গ", "দৃষ্টিভঙ্গি"},
	"কলাম":       {"কলাম", "লেখা", "স্মরণ", "বিশ্লেষণ"},
	"সম্পাদকীয়": {"সম্পাদকীয়"},

	"ক্রিকেট": {"ক্রিকেট", "টেস্ট", "ওয়ানডে", "টি-টোয়েন্টি", "উইকেট", "ব্যাটার", "বোলার", "বিসিবি", "আইসিসি", "বিপিএল", "সাকিব", "মুশফিক", "ইনিংস", "স্পিনার", "পেসার", "টাইগার", "ওভার"},
	"ফুটবল":   {"ফুটবল", "গোল", "লিগ", "বিশ্বকাপ", "মেসি", "রোনালদো", "বাফুফে", "ফিফা", "বার্সেলোনা", "রিয়াল", "সেমিফাইনাল", "ম্যানচেস্টার", "লিভারপুল", "আর্সেনাল"},

	"অর্থনীতি":       {"অর্থনীতি", "ব্যাংক", "ডলার", "টাকা", "বাজার", "দাম", "বাজেট", "রপ্তানি", "আমদানি", "শেয়ার", "মূল্যস্ফীতি", "বিনিয়োগ", "রিজার্ভ", "ঋণ", "কর", "এনবিআর", "ঋণ", "পণ্য"},
	"বিশ্ব অর্থনীতি": {"মার্কিন", "চীন", "তেলের", "স্বর্ণ", "ফেডারেল", "আইএমএফ", "বিশ্বব্যাংক", "বৈশ্বিক", "আন্তর্জাতিক বাজার", "শুল্ক", "ওপেক", "ইউরো"},
	"সংগঠন সংবাদ":    {"সংগঠন", "চেম্বার", "এফবিসিসিআই", "ব্যবসায়ী", "সমিতি", "বিজিএমইএ", "বিকেএমইএ", "উদ্যোক্তা", "ঢাকা চেম্বার"},

	"টিভি ও সিনেমা": {"সিনেমা", "চলচ্চিত্র", "নাটক", "অভিনেতা", "অভিনেত্রী", "টিভি", "ওয়েব সিরিজ", "পরিচালক", "মুক্তি", "বক্স অফিস", "বলিউড", "হলিউড", "অভিনয়", "ছবি"},
	"মঞ্চ ও সংগীত":  {"গান", "সংগীত", "শিল্পী", "কনসার্ট", "মঞ্চ", "নাট্য", "গায়ক", "গায়িকা", "অ্যালবাম", "ব্যান্ড", "নৃত্য", "গীতিকার"},

	"সুস্থতা":                    {"স্বাস্থ্য", "রোগ", "ডায়াবেটিস", "ঘুম", "ব্যায়াম", "ওজন", "চিকিৎসক", "ভিটামিন", "ক্যানসার", "হৃদ", "চিকিৎসা", "সুস্থ"},
	"সম্পর্ক ও পরিবার":           {"সম্পর্ক", "পরিবার", "বিয়ে", "দাম্পত্য", "মা", "বাবা", "সন্তান", "প্রেম", "বন্ধু", "স্বামী", "স্ত্রী"},
	"পড়াশোনা ও ক্যারিয়ার":      {"ক্যারিয়ার", "চাকরি", "শিক্ষার্থী", "বিশ্ববিদ্যালয়", "ভর্তি", "বৃত্তি", "পরীক্ষা", "দক্ষতা", "শিক্ষা"},
	"ভ্রমণ":                      {"ভ্রমণ", "ঘুরতে", "পর্যটন", "পর্যটক", "সৈকত", "দ্বীপ", "ট্যুর", "সফর"},
	"ফ্যাশন ও সৌন্দর্য":          {"ফ্যাশন", "সৌন্দর্য", "ত্বক", "চুল", "পোশাক", "প্রসাধনী", "মেকআপ", "গয়না"},
	"খাদ্য ও রেসিপি":             {"রেসিপি", "খাবার", "রান্না", "খাদ্য", "পুষ্টি", "মিষ্টি", "ইফতার", "পিঠা", "ফল"},
	"ডায়েরি":                    {"ডায়েরি", "স্মৃতি", "অভিজ্ঞতা"},
	"পোষাপ্রাণী":                 {"পোষা", "বিড়াল", "কুকুর", "প্রাণী", "পাখি"},
	"স্পটলাইট":                   {"স্পটলাইট", "সাক্ষাৎকার", "ব্যক্তিত্ব"},
	"শিশুর যত্ন শিশুর বেড়ে উঠা": {"শিশু", "শিশুর", "নবজাতক", "বাচ্চা"},

	"বিজ্ঞান, প্রযুক্তি, গেজেটস": {"বিজ্ঞান", "গবেষণা", "ফোন", "স্মার্টফোন", "গ্যাজেট", "মহাকাশ", "ল্যাপটপ", "নাসা", "ইসরো", "এআই", "কৃত্রিম বুদ্ধিমত্তা", "চ্যাটজিপিটি", "প্রযুক্তি", "অ্যাপ", "ইন্টারনেট", "সাইবার"},
	"স্টার্টআপ":                  {"স্টার্টআপ", "উদ্যোক্তা", "বিনিয়োগ", "ফান্ডিং", "ইউনিকর্ন", "ডিজিটাল"},
	"অটো মোবাইল":                 {"গাড়ি", "মোটরসাইকেল", "অটো", "ইলেকট্রিক", "ইভি", "টেসলা", "বাইক", "যান"},
}

// minBlockStories is how many stories a matched block is filled up to, so a
// sub-section is never a stub of one or two cards.
const minBlockStories = 5

func isCatchAll(title string) bool { return strings.HasPrefix(title, "অন্যান্য") }

// score is how well a story fits a sub-section's words: two for each in its
// headline, one for each only in its summary. A word counts as itself, with
// Bangla endings (কবির, কবিকে), not as the start of another word
// (মাদকবিরোধী, and ব্যাটারি is no ব্যাটার: domain.HasWord).
func score(a domain.Article, words []string) int {
	n := 0
	for _, w := range words {
		if domain.HasWord(a.Title, w) {
			n += 2
		} else if domain.HasWord(a.Summary, w) {
			n++
		}
	}
	return n
}

// bestSub is the sub-section among specs whose words the story's headline
// has most of (the first of them on a tie), "" if it has none: a story that
// fits two goes under the one it fits better (a policeman hurt by his son is
// অপরাধ, not দুর্ঘটনা).
func bestSub(a domain.Article, specs []BlockSpec) string {
	best, most := "", 0
	for _, sp := range specs {
		n := 0
		for _, w := range subsectionKeywords[sp.Title] {
			if domain.HasWord(a.Title, w) {
				n++
			}
		}
		if n > most {
			best, most = sp.Title, n
		}
	}
	return best
}

// buildBlocks fills a category's blocks from its stories (newest first).
// The opening block takes the newest ones; each sub-section takes the unused
// stories that match its keywords (topped up to a row), the catch-all takes
// what is left, and a sub-section nothing matches is left out.
func buildBlocks(category string, specs []BlockSpec, pool []domain.Article) []Block {
	if len(specs) == 0 || len(pool) == 0 {
		return nil
	}
	used := map[string]bool{}
	take := func(match func(domain.Article) bool, max int) []domain.Article {
		var out []domain.Article
		for _, a := range pool {
			if len(out) >= max {
				break
			}
			id := a.ID.String()
			if !used[id] && match(a) {
				used[id] = true
				out = append(out, a)
			}
		}
		return out
	}
	anyStory := func(domain.Article) bool { return true }
	href := "/?category=" + category

	var blocks []Block
	for i, sp := range specs {
		var stories []domain.Article
		switch {
		case i == 0 || isCatchAll(sp.Title):
			stories = take(anyStory, sp.Cards)
		default:
			words := subsectionKeywords[sp.Title]
			stories = take(func(a domain.Article) bool { return score(a, words) > 0 }, sp.Cards)
			if len(stories) == 0 {
				continue
			}
			if len(stories) < minBlockStories {
				// Fill only with stories no later sub-section wants.
				later := specs[i+1:]
				stories = append(stories, take(func(a domain.Article) bool { return !wantedLater(a, later) }, minBlockStories-len(stories))...)
			}
		}
		if len(stories) == 0 {
			continue
		}
		blocks = append(blocks, Block{Key: sp.Key, Title: sp.Title, Layout: sp.Layout, Href: href, S: stories})
	}
	return blocks
}

// at returns the nth story of a block, or nil when it has fewer, so a
// template draws only the cards it has stories for.
func at(list []domain.Article, i int) *domain.Article {
	if i < 0 || i >= len(list) {
		return nil
	}
	return &list[i]
}

func fields(s string) []string { return strings.Fields(s) }

// wantedLater reports whether a story matches the keywords of a block still to
// be filled.
func wantedLater(a domain.Article, later []BlockSpec) bool {
	for _, sp := range later {
		if words := subsectionKeywords[sp.Title]; len(words) > 0 && score(a, words) > 0 {
			return true
		}
	}
	return false
}

// categoryPoolSize is how many of a section's newest stories its page draws
// from: the blocks first, then the list under them.
const categoryPoolSize = 300

// borrowed: the sections the outlets hardly feed (সাহিত্য, বিশ্লেষণ,
// এক্সপ্লেইনার) take stories from other sections whose headline fits, as
// The Daily Star's own sections do. Each keeps its own section's label.
var borrowed = map[string][]string{
	"literature": {"সাহিত্য", "নতুন বই", "কবি", "কবিতা", "লেখক", "উপন্যাস", "ছোটগল্প", "গল্পকার", "প্রকাশনা", "সংস্কৃতি", "চিত্রকলা", "চিত্রশিল্পী", "নাট্য", "বইমেলা", "বাংলা একাডেমি", "শিল্পকলা", "জাদুঘর", "ঐতিহ্য"},
	// (not "প্রভাব", "সংকট", "অর্থনীতি": a cyclone's and gold's news were বিশ্লেষণ)
	"analysis":  {"বিশ্লেষণ", "পর্যালোচনা"},
	"explainer": {"কেন ", "কেন?", "কীভাবে", "যেভাবে", "কী?", "কারা ", "কারা?", "কোথায়", "কী হবে", "কী বলছে", "যা জানা", "জেনে নিন"},
}

// listStories returns up to max of a section's newest published stories
// ("" means every section), a hundred at a time.
func (h *PublicHandler) listStories(category string, max int) []domain.Article {
	var out []domain.Article
	for page := 1; len(out) < max; page++ {
		list, total, err := h.articleUC.List(page, 100, category, "published")
		if err != nil || len(list) == 0 {
			break
		}
		out = append(out, list...)
		if int64(page*100) >= total {
			break
		}
	}
	if len(out) > max {
		out = out[:max]
	}
	return out
}

// categoryPool is the stories a section page shows, newest first.
func (h *PublicHandler) categoryPool(category string) []domain.Article {
	return h.categoryPoolN(category, categoryPoolSize)
}

// categoryPoolN is a section's stories from its newest n, as its page
// shows them (the front page draws a chosen category's from fewer).
func (h *PublicHandler) categoryPoolN(category string, n int) []domain.Article {
	return h.sectionPool(category, n, true)
}

// sectionPool is a section's stories from its newest n: its own, those of
// other sections whose headline fits it (borrowed), and, with lend, its
// nearest section's when it has too few (not on the front page: a film
// star's news is not সাহিত্য there).
func (h *PublicHandler) sectionPool(category string, n int, lend bool) []domain.Article {
	pool := h.withPhotos(h.listStories(category, n), 0)
	words, ok := borrowed[category]
	if !ok || len(pool) >= 40 {
		return pool
	}
	for _, a := range h.withPhotos(h.listStories("", n), 0) {
		if a.Category != category && score(domain.Article{Title: a.Title}, words) > 0 {
			pool = append(pool, a)
		}
	}
	sort.SliceStable(pool, func(i, j int) bool { return pool[i].PublishedAt.After(pool[j].PublishedAt) })
	// Still too few for its opening block: lean on the nearest section, as
	// the front page's সংস্কৃতি and বিশ্লেষণ do.
	if near, ok := nearestSection[category]; ok && lend && len(pool) < minSectionStories {
		seen := map[string]bool{}
		for _, a := range pool {
			seen[a.ID.String()] = true
		}
		for _, a := range h.withPhotos(h.listStories(near, minSectionStories*2), 0) {
			if len(pool) >= minSectionStories*2 {
				break
			}
			if !seen[a.ID.String()] {
				pool = append(pool, a)
			}
		}
	}
	return pool
}

// nearestSection lends its stories to a section that has almost none.
var nearestSection = map[string]string{"literature": "entertainment", "analysis": "opinion"}

// minSectionStories is the fewest stories a section page is shown with.
const minSectionStories = 7

// unused returns the stories of pool that no block shows, in order.
func unused(pool []domain.Article, blocks []Block) []domain.Article {
	shown := map[string]bool{}
	for _, b := range blocks {
		for _, a := range b.S {
			shown[a.ID.String()] = true
		}
	}
	var out []domain.Article
	for _, a := range pool {
		if !shown[a.ID.String()] {
			out = append(out, a)
		}
	}
	return out
}
