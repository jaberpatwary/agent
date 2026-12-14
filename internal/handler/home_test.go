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

// With one category chosen, the front page keeps every section: its own
// under its name, the others under its sub-sections' names, then its name
// again; no story twice, none from the opening stories.
func TestFrontPageForOneCategoryKeepsEverySection(t *testing.T) {
	all := append(sportsStories(200), testArticles("bangladesh", 30)...)
	h := &PublicHandler{articleUC: storeUC{all: all}}
	lead := all[:17]
	got := h.frontSections(parseTopics("sports"), lead)
	if len(got) != len(homeSlots) {
		t.Fatalf("%d sections, want %d", len(got), len(homeSlots))
	}
	seen := map[uuid.UUID]bool{}
	for _, a := range lead {
		seen[a.ID] = true
	}
	titles := map[string]string{}
	for _, sp := range homeSlots {
		sec := got[sp.key]
		titles[sp.key] = sec.Title
		if sec.Href != "/?category=sports" || len(sec.S) == 0 || len(sec.S) > sp.n {
			t.Errorf("%s: %q %s, %d stories", sp.key, sec.Title, sec.Href, len(sec.S))
		}
		for _, a := range sec.S {
			if a.Category != "sports" || seen[a.ID] {
				t.Errorf("%s: %q shown twice or not sports", sp.key, a.Title)
			}
			seen[a.ID] = true
		}
	}
	if titles["sports"] != "খেলা" || titles["business"] != "ক্রিকেট" || titles["entertainment"] != "ফুটবল" || titles["lifestyle"] != "অন্যান্য খেলা" || titles["international"] != "খেলা" {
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
	for _, want := range []string{"> খেলা <", "> ক্রিকেট <", "> ফুটবল <", "> অন্যান্য খেলা <", ">খেলা</a></li>", "news-section-layout-9", "news-section-layout-31"} {
		if !strings.Contains(out, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
}

// With two categories, each has its own section, and the others go to
// them in turn; with none, each section is its own category's.
func TestFrontPageSectionsTakeTurns(t *testing.T) {
	all := append(sportsStories(120), testArticles("bangladesh", 80)...)
	h := &PublicHandler{articleUC: storeUC{all: all}}
	got := h.frontSections(parseTopics("bangladesh,sports"), nil)
	if got["sports"].Title != "খেলা" || got["bangladesh"].Title != "সংবাদ" || got["business"].Href != "/?category=bangladesh" || got["entertainment"].Href != "/?category=sports" {
		t.Errorf("sports %q, bangladesh %q, business %s, entertainment %s", got["sports"].Title, got["bangladesh"].Title, got["business"].Href, got["entertainment"].Href)
	}
	plain := h.frontSections(Topics{}, nil)
	if plain["bangladesh"].Title != "সংবাদ" || plain["international"] != nil || len(plain["sports"].S) != 14 {
		t.Errorf("with no choice: %+v", plain)
	}
}

// A chosen category whose stories the opening ones took all of gives its
// place to another; every category chosen is the page as it is.
func TestFrontPageEmptyOwnPlaceAndEveryCategory(t *testing.T) {
	op := testArticles("opinion", 2)
	all := append(append([]domain.Article{}, op...), sportsStories(60)...)
	h := &PublicHandler{articleUC: storeUC{all: all}}
	got := h.frontSections(parseTopics("opinion,sports"), op)
	if got["opinion"] == nil || got["opinion"].Href != "/?category=sports" {
		t.Errorf("মতামত's place: %+v", got["opinion"])
	}
	every := h.frontSections(parseTopics(strings.Join(topicOrder, ",")), op)
	if every["opinion"] == nil || every["opinion"].Title != "মতামত" || len(every["opinion"].S) != 2 {
		t.Errorf("every category chosen: মতামত %+v", every["opinion"])
	}
}
