package handler

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"bangla-news-aggregator/english/backend/domain"
	"bangla-news-aggregator/english/backend/repository"
	"bangla-news-aggregator/english/backend/usecase"
)

func story(section, sub string, i int, rewritten bool) domain.Article {
	a := domain.Article{ID: uuid.New(), Title: fmt.Sprintf("%s %s story %d", section, sub, i), Summary: "A summary.",
		ImageURL: "/img/x.jpg", SourceName: "Dhaka Tribune", SourceURL: fmt.Sprintf("https://example.com/%s/%d", sub, i),
		Section: section, Sub: sub, Rewritten: rewritten, PublishedAt: time.Now().Add(-time.Duration(i) * time.Minute), CreatedAt: time.Now()}
	if rewritten {
		a.Content = "<p>First paragraph.</p><p>Second paragraph.</p>"
	}
	return a
}

func sampleStories() []domain.Article {
	var out []domain.Article
	i := 0
	for _, s := range domain.Sections {
		for _, sub := range s.Subs {
			for k := 0; k < 3; k++ {
				out = append(out, story(s.Key, sub.Key, i, k%2 == 0))
				i++
			}
		}
	}
	return out
}

// memRepo is the stories table in memory: what the portal's pages ask of it.
type memRepo struct {
	repository.ArticleRepository
	all []domain.Article
}

func (m memRepo) Latest(n int) []domain.Article { return m.all[:min(n, len(m.all))] }

func (m memRepo) BySection(section, sub string, limit int) []domain.Article {
	var out []domain.Article
	for _, a := range m.all {
		if a.Section == section && (sub == "" || a.Sub == sub) && len(out) < limit {
			out = append(out, a)
		}
	}
	return out
}

func tpl(t *testing.T) *template.Template {
	t.Helper()
	return template.Must(template.New("").Funcs(funcs()).ParseGlob("../../frontend/templates/*.html"))
}

func draw(t *testing.T, name string, data map[string]any) string {
	t.Helper()
	data["HeaderNews"] = sampleStories()[:3]
	var b bytes.Buffer
	if err := tpl(t).ExecuteTemplate(&b, name, data); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return b.String()
}

func TestEveryPageDraws(t *testing.T) {
	all := sampleStories()
	portal := usecase.NewPortal(memRepo{all: all})
	home := draw(t, "en_home.html", map[string]any{"Blocks": portal.Home()})
	for _, want := range []string{"news-section-layout-40", "Top News", "/en/article/", "/en/static/swallow.css", "site-nav-header", "/epaper", "site-footer"} {
		if !strings.Contains(home, want) {
			t.Errorf("home lacks %q", want)
		}
	}
	for _, sec := range domain.Sections {
		p := portal.Section(sec, domain.Sub{}, 1)
		out := draw(t, "en_section.html", map[string]any{"Title": p.Title, "Href": p.Href, "Blocks": p.Blocks, "List": all[:5], "Page": 1, "HasMore": true})
		if len(p.Blocks) > 0 && strings.Count(out, "-layout-") < len(p.Blocks) {
			t.Errorf("%s page draws %d of its %d blocks", sec.Key, strings.Count(out, "-layout-"), len(p.Blocks))
		}
		if !strings.Contains(out, "data-next") {
			t.Errorf("%s page has no Load More", sec.Key)
		}
		if len(sec.Subs) > 0 {
			sp := portal.Section(sec, sec.Subs[0], 1)
			draw(t, "en_section.html", map[string]any{"Title": sp.Title, "Href": sp.Href, "Blocks": sp.Blocks, "List": sp.List, "Page": 1})
		}
	}
	art := draw(t, "en_article.html", map[string]any{"A": all[0], "Related": all[1:4], "Picks": all[4:8]})
	for _, want := range []string{"Photo: Collected", "Source:", "Editor's Pick", "Related News", "Second paragraph"} {
		if !strings.Contains(art, want) {
			t.Errorf("article lacks %q", want)
		}
	}
	brief := draw(t, "en_article.html", map[string]any{"A": all[1]})
	if !strings.Contains(brief, "Read the full story at Dhaka Tribune") {
		t.Error("a brief does not link to its source")
	}
	draw(t, "en_todays.html", map[string]any{"List": all[:20], "Page": 1, "HasMore": true})
	draw(t, "en_search.html", map[string]any{"Query": "story", "List": all[:10], "Total": int64(40), "Page": 1, "Pages": 4, "Seconds": "0.21"})
	draw(t, "en_error.html", map[string]any{})
}
