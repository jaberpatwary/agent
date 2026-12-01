package handler

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	endomain "bangla-news-aggregator/english/backend/domain"
	"bangla-news-aggregator/epaper/backend/domain"
)

// The hosted site's (Render, main) tests of the e-paper's pages.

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
	for _, s := range endomain.Sections {
		for _, sub := range s.Subs {
			for k := 0; k < 3; k++ {
				out = append(out, story(s.Key, sub.Key, i, k%2 == 0))
				i++
			}
		}
	}
	return out
}

// tuesday is a day the Star prints its Lifestyle supplement.
var tuesday = time.Date(2026, 11, 17, 0, 0, 0, 0, domain.Dhaka)

func tpl(t *testing.T) *template.Template {
	t.Helper()
	return template.Must(template.New("").Funcs(funcs()).ParseGlob("../../frontend/templates/*.html"))
}

func draw(t *testing.T, name string, data map[string]any) string {
	t.Helper()
	var b bytes.Buffer
	if err := tpl(t).ExecuteTemplate(&b, name, data); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return b.String()
}

func TestEPaperDraws(t *testing.T) {
	all := sampleStories()
	pages := domain.LayoutEdition(all, tuesday)
	byID := map[string]domain.Article{}
	for _, a := range all {
		byID[a.ID.String()] = a
	}
	drawn, groups, main := domain.DrawPages("2026-11-17", pages, byID)
	data := map[string]any{"Date": "2026-11-17", "Day": tuesday,
		"Pages": drawn, "Groups": groups, "Page": 1, "View": 2, "Dates": []string{"2026-11-17", "2026-11-16"},
		"BanglaDate": domain.BanglaDate(tuesday), "PageCount": main, "Ticker": all[:3]}
	out := draw(t, "en_epaper.html", data)
	for _, want := range []string{"np-front", "Journalism Without Fear or Favour", "DHAKA TUESDAY NOVEMBER 17, 2026", "AGRAHAYAN 2, 1433 BS",
		"data-story=", `<template id="st-`, "Dhaka Edition", `value="2026-11-17"`, "YOUR RIGHT", "REGD. NO. DA 781", "VOL. XXXVI NO. 293",
		"JAMADIUS SANI 6, 1448 HIJRI", "PLUS LIFE STYLE: TK 15.00", "PHOTO: COLLECTED", "SEE PAGE 2 COL", "FROM PAGE 1", "np-k-photo", "np-k-jump",
		`class="np-folio"`, "/epaper/static/emblem.svg", `class="np-bizmast"`, "FOUNDER EDITOR:", "EDITOR &amp; PUBLISHER:", "ARTS &amp; ENTERTAINMENT",
		"Breaking News", "Text View", "Full View", "Dload Image", "font-inc", "Listen", "1: FRONT", "ep-clipview",
		`<optgroup label="Business">`, "1: BIZFRONT", `<optgroup label="Lifestyle">`, "MOST POPULAR ARTICLE", "CONTACT US", "FAQs",
		"This website is using cookies.", "All Rights Reserved."} {
		if !strings.Contains(out, want) {
			t.Errorf("e-paper lacks %q", want)
		}
	}
	if n := strings.Count(out, `class="np-page`); n != len(pages) {
		t.Errorf("%d pages drawn, want %d", n, len(pages))
	}
	// Every box stands where the Star's plan puts it, in the paper's units.
	if !strings.Contains(out, `style="width:1008px;height:1548px"`) || !strings.Contains(out, `class="np-story np-box np-k-story np-lead`) {
		t.Error("the pages are not set on the Star's page plans")
	}
	if n := strings.Count(out, `<figure class="np-pic"`); n < len(pages) {
		t.Errorf("only %d photos on %d pages", n, len(pages))
	}
	// The Id button (a page as an InDesign file) is only on the copy opened
	// on the computer it runs on, never on the hosted site.
	if strings.Contains(out, "data-indd") {
		t.Error("the hosted e-paper has the InDesign button")
	}
	data["InDesign"] = true
	if !strings.Contains(draw(t, "en_epaper.html", data), "data-indd") {
		t.Error("the e-paper on this computer has no InDesign button")
	}
	draw(t, "en_epaper.html", map[string]any{"NoEdition": true, "View": 1, "Page": 1})
	faq := draw(t, "en_epaper_faq.html", map[string]any{})
	if !strings.Contains(faq, "Frequently Asked Questions") {
		t.Error("FAQ page lacks its heading")
	}
}

func TestOnlyThisComputerGetsTheInDesignButton(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost:8082": true, "127.0.0.1:8082": true, "[::1]:8082": true, "LOCALHOST": true, "localhost": true,
		"bangla-news-portal.onrender.com": false, "192.168.1.20:8082": false, "localhost.example.com": false, "": false,
	} {
		if got := onThisComputer(&http.Request{Host: host}); got != want {
			t.Errorf("%q: Id button %v, want %v", host, got, want)
		}
	}
	t.Setenv("RENDER", "true") // the hosted site, whatever Host its proxy passes on
	if onThisComputer(&http.Request{Host: "localhost:8082"}) {
		t.Error("the site on Render shows the Id button")
	}
}
