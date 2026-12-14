package handler

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"bangla-news-aggregator/internal/domain"
	"bangla-news-aggregator/internal/usecase"
)

// storeUC lists stories kept in memory, as the database would.
type storeUC struct {
	usecase.ArticleUsecase
	all []domain.Article // newest first
}

func (s storeUC) List(page, size int, category, status string) ([]domain.Article, int64, error) {
	want := map[string]bool{}
	for _, k := range strings.Split(category, ",") {
		want[k] = true
	}
	var in []domain.Article
	for _, a := range s.all {
		if category == "" || want[a.Category] {
			in = append(in, a)
		}
	}
	from, to := (page-1)*size, page*size
	if from > len(in) {
		from = len(in)
	}
	if to > len(in) {
		to = len(in)
	}
	return in[from:to], int64(len(in)), nil
}

// sportsStories are n sports stories, newest first: cricket, football and
// athletics in turn.
func sportsStories(n int) []domain.Article {
	kinds := []string{"ক্রিকেট ম্যাচে জয়", "ফুটবল লিগে ড্র", "দৌড় প্রতিযোগিতা"}
	out := make([]domain.Article, n)
	for i := range out {
		out[i] = domain.Article{ID: uuid.New(), Title: fmt.Sprintf("%s %d", kinds[i%3], i), ImageURL: "/img/x.jpg",
			Category: "sports", Status: "published", PublishedAt: time.Now().Add(-time.Duration(i) * time.Minute)}
	}
	return out
}

// With one category chosen, the front page has its section under its name
// and others under its sub-sections' names, no title twice; the rest is
// under আরও খবর; no story twice, none from the opening stories.
func TestFrontPageForOneCategoryKeepsEverySection(t *testing.T) {
	all := append(sportsStories(200), testArticles("bangladesh", 30)...)
	h := &PublicHandler{articleUC: storeUC{all: all}}
	lead, got := h.frontPage(parseTopics("sports"), nil)
	if len(lead) != 17 {
		t.Fatalf("%d opening stories", len(lead))
	}
	if len(got) != 5 || got["more"] == nil || len(got["more"].S) != 20 || got["more"].Href != "/latest" {
		t.Fatalf("%d sections: %v", len(got), got)
	}
	seen := map[uuid.UUID]bool{}
	for _, a := range lead {
		if a.Category != "sports" || seen[a.ID] {
			t.Errorf("opening story %q", a.Title)
		}
		seen[a.ID] = true
	}
	titles := map[string]string{}
	for _, sp := range append(homeSlots, homeSlot{key: "more", n: 20}) {
		sec := got[sp.key]
		if sec == nil {
			continue
		}
		titles[sp.key] = sec.Title
		if (sec.Href != "/?category=sports" && sp.key != "more") || len(sec.S) == 0 || len(sec.S) > sp.n {
			t.Errorf("%s: %q %s, %d stories", sp.key, sec.Title, sec.Href, len(sec.S))
		}
		for _, a := range sec.S {
			if a.Category != "sports" || seen[a.ID] {
				t.Errorf("%s: %q shown twice or not sports", sp.key, a.Title)
			}
			seen[a.ID] = true
		}
	}
	if titles["sports"] != "খেলা" || titles["business"] != "ক্রিকেট" || titles["entertainment"] != "ফুটবল" || titles["lifestyle"] != "অন্যান্য খেলা" || titles["more"] != "আরও খবর" {
		t.Errorf("titles: %v", titles)
	}
	for _, a := range got["business"].S {
		if !strings.HasPrefix(a.Title, "ক্রিকেট") {
			t.Errorf("ক্রিকেট holds %q", a.Title)
		}
	}
	for _, a := range got["lifestyle"].S {
		if !strings.HasPrefix(a.Title, "দৌড়") {
			t.Errorf("অন্যান্য খেলা holds %q", a.Title)
		}
	}
	out := render(t, "index.html", map[string]any{"Front": true, "Cat": got, "Articles": lead, "Page": 1, "Topics": parseTopics("sports")})
	for _, want := range []string{"খেলা", "ক্রিকেট", "ফুটবল", "অন্যান্য খেলা", "আরও খবর"} {
		if n := strings.Count(out, "> "+want+" </a></h2>"); n != 1 {
			t.Errorf("the page has the title %q %d times", want, n)
		}
	}
}

// With two categories, a big one does not crowd out the other at the top:
// the opening stories take them in turn; each has its own section, and the
// others go to them in turn.
func TestFrontPageSectionsTakeTurns(t *testing.T) {
	all := append(testArticles("bangladesh", 300), sportsStories(30)...)
	all = append(all, testArticles("opinion", 3)...)
	h := &PublicHandler{articleUC: storeUC{all: all}}
	lead, got := h.frontPage(parseTopics("bangladesh,sports"), nil)
	n := map[string]int{}
	for _, a := range lead[:12] {
		n[a.Category]++
	}
	if n["bangladesh"] != 6 || n["sports"] != 6 || len(lead) != 17 {
		t.Errorf("opening stories: %v of %d", n, len(lead))
	}
	// (the top columns: the two by name, then খেলা's sub-sections, these
	// বাংলাদেশ stories matching none of its; বাংলাদেশ's own place, সংবাদ)
	if got["sports"].Title != "বাংলাদেশ" || got["business"].Title != "খেলা" || got["entertainment"].Title != "ক্রিকেট" || got["lifestyle"].Title != "ফুটবল" || got["bangladesh"].Title != "সংবাদ" {
		t.Errorf("columns %q %q %q %q, bangladesh %q", got["sports"].Title, got["business"].Title, got["entertainment"].Title, got["lifestyle"].Title, got["bangladesh"].Title)
	}
}

// The four columns at the top are the chosen categories, by name, as The
// Daily Star's are its খেলা, বাণিজ্য, বিনোদন, জীবনযাপন.
func TestFrontPageTopColumnsAreTheChoice(t *testing.T) {
	all := append(testArticles("bangladesh", 300), sportsStories(30)...)
	all = append(all, testArticles("international", 50)...)
	all = append(all, testArticles("opinion", 3)...)
	all = append(all, testArticles("business", 40)...)
	all = append(all, testArticles("entertainment", 40)...) // (not chosen: else every one is)
	h := &PublicHandler{articleUC: storeUC{all: all}}
	_, got := h.frontPage(parseTopics("bangladesh,international,opinion,sports"), nil)
	for i, want := range []string{"বাংলাদেশ", "আন্তর্জাতিক", "মতামত", "খেলা"} {
		if sec := got[topColumns[i].key]; sec == nil || sec.Title != want || len(sec.S) == 0 {
			t.Errorf("column %d: %+v, want %s", i+1, sec, want)
		}
	}
	if len(got["entertainment"].S) != 3 { // (all of মতামত's three)
		t.Errorf("মতামত: %d stories", len(got["entertainment"].S))
	}
	// A fifth category is under its name further down.
	_, got = h.frontPage(parseTopics("bangladesh,international,opinion,sports,business"), nil)
	named := false
	for k, sec := range got {
		if sec.Title == "বাণিজ্য" {
			named = k != "business" // (its own place is a top column, taken)
		}
	}
	if !named {
		t.Errorf("no বাণিজ্য section further down: %+v", got)
	}
}

// Categories with few stories still have their sections under their names:
// the opening stories leave them enough.
func TestFrontPageFewStoriesKeepTheirSections(t *testing.T) {
	all := append(testArticles("lifestyle", 9), testArticles("opinion", 3)...)
	all = append(all, testArticles("bangladesh", 40)...)
	h := &PublicHandler{articleUC: storeUC{all: all}}
	lead, got := h.frontPage(parseTopics("opinion,lifestyle"), nil)
	if len(lead) != 4 || got["sports"] == nil || got["sports"].Title != "মতামত" || len(got["sports"].S) != 3 ||
		got["business"] == nil || got["business"].Title != "জীবনযাপন" || len(got["business"].S) != 5 {
		t.Errorf("%d opening stories; sections %+v", len(lead), got)
	}
}

// Every category offered chosen (every one with stories) is the page as it
// is with no choice.
func TestFrontPageEveryCategoryChosen(t *testing.T) {
	all := append(sportsStories(20), testArticles("bangladesh", 20)...)
	h := &PublicHandler{articleUC: storeUC{all: all}}
	newest := all[:20]
	lead, got := h.frontPage(parseTopics("bangladesh,sports"), newest)
	if len(lead) != 20 || got["bangladesh"].Title != "সংবাদ" || len(got["bangladesh"].S) != 14 || got["international"] != nil {
		t.Errorf("%d opening stories; sections %+v", len(lead), got)
	}
	plain := (&PublicHandler{articleUC: storeUC{all: all}}).plainSections()
	if len(plain) != len(got) {
		t.Errorf("%d sections, %d with no choice", len(got), len(plain))
	}
}

// Whatever is chosen, no title is on the front page twice.
func TestFrontPageNoTitleTwice(t *testing.T) {
	all := append(testArticles("bangladesh", 300), sportsStories(60)...)
	for _, k := range []string{"international", "education", "business", "entertainment", "lifestyle", "technology", "opinion", "environment"} {
		all = append(all, testArticles(k, 40)...)
	}
	h := &PublicHandler{articleUC: storeUC{all: all}}
	for _, choice := range []string{"sports", "bangladesh", "bangladesh,sports", "international,education,business", "entertainment,lifestyle", "opinion", "bangladesh,international,opinion,sports"} {
		_, got := h.frontPage(parseTopics(choice), nil)
		seen := map[string]string{}
		for k, sec := range got {
			if other, ok := seen[sec.Title]; ok {
				t.Errorf("%s: %q in %s and %s", choice, sec.Title, k, other)
			}
			seen[sec.Title] = k
		}
	}
}

// A story goes under the sub-section it fits best, and none takes a story
// for a word every story has.
func TestBestSub(t *testing.T) {
	specs := categoryBlocks["bangladesh"]
	for _, c := range []struct{ title, want string }{
		{"মাদকাসক্ত ছেলের হামলায় পুলিশ কর্মকর্তা আহত", "অপরাধ ও বিচার"},
		{"যশোরে ট্রাকের ধাক্কায় মোটরসাইকেল আরোহী তিন তরুণের মৃত্যু", "দুর্ঘটনা ও অগ্নিকাণ্ড"},
		{"হাম ও উপসর্গজনিত জটিলতায় ৮ শিশুর মৃত্যু", ""},
		{"এক দিনে ডেঙ্গু আক্রান্ত ৭৯৮ জন, মোট মৃত্যু ৫৩৫", ""},
		{"শেরপুরে অটোরিকশা চালক খুনে গ্রেফতার ৩, উদ্ধার ছিনতাইকৃত অটোরিকশা", "অপরাধ ও বিচার"},
		{"না ফেরার দেশে বাংলাদেশ নারী ফুটবল দলের কোচ", ""},
		{"ইউনিয়ন পরিষদ নির্বাচনে প্রার্থিতার যোগ্যতা ও অযোগ্যতা নির্ধারণ", "রাজনীতি"},
	} {
		if got := bestSub(domain.Article{Title: c.title}, specs); got != c.want {
			t.Errorf("%s: got %q, want %q", c.title, got, c.want)
		}
	}
}

// Every chosen category is on the page under its name, also one with a
// story or two of its own and the rest lent by another chosen one (সাহিত্য
// by বিনোদন, বিশ্লেষণ by মতামত): its own are not taken by the opening stories.
func TestFrontPageThinCategoriesKeepTheirColumns(t *testing.T) {
	all := append(testArticles("entertainment", 20), testArticles("literature", 1)...)
	all = append(all, testArticles("analysis", 1)...)
	all = append(all, testArticles("opinion", 3)...)
	all = append(all, testArticles("bangladesh", 40)...)
	h := &PublicHandler{articleUC: storeUC{all: all}}
	for _, choice := range []string{"entertainment,literature,analysis", "entertainment,literature", "literature,analysis", "opinion,analysis"} {
		lead, got := h.frontPage(parseTopics(choice), nil)
		inLead := map[string]bool{}
		for _, a := range lead {
			inLead[a.Category] = true
		}
		for i, k := range parseTopics(choice).Keys {
			sec := got[topColumns[i].key]
			if sec == nil || sec.Title != categoryLabel(k) {
				t.Errorf("%s: column %d is %+v, want %s", choice, i+1, sec, categoryLabel(k))
				continue
			}
			own := false
			for _, a := range sec.S {
				own = own || a.Category == k
				if a.Category != k { // (no বিনোদন story lent to সাহিত্য here)
					t.Errorf("%s: %s's column has a %s story", choice, k, a.Category)
				}
			}
			if !own && inLead[k] {
				t.Errorf("%s: %s's own story opens the page, not in its column", choice, k)
			}
		}
	}
}
