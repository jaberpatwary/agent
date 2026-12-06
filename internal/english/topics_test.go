package english

import (
	"strings"
	"testing"
)

// A reader's choice made on the Bangla site holds here: each Bangla
// category stands for its English sections and sub-sections.
func TestScopeOfABanglaChoice(t *testing.T) {
	sc := newScope("sports,education,unknown")
	if !sc.on() || sc.names() != "Sports, Education" {
		t.Fatalf("choice %v named %q", sc.keys, sc.names())
	}
	for _, c := range []struct {
		section, sub string
		shown        bool
	}{
		{"sports", "cricket", true}, {"sports", "", true}, {"news", "education", true}, {"youth", "campus-life", true},
		{"news", "politics", false}, {"opinion", "views", false}, {"culture", "music", false},
	} {
		if got := sc.allows(c.section, c.sub); got != c.shown {
			t.Errorf("%s/%s shown %v", c.section, c.sub, got)
		}
	}
	if !sc.allowsSection("news") || sc.allowsSection("opinion") {
		t.Errorf("sections: news (education) shown, opinion not")
	}
	list := []Article{story("sports", "cricket", 1, true), story("opinion", "views", 2, true), story("news", "education", 3, true)}
	if got := sc.only(list); len(got) != 2 || got[1].Sub != "education" {
		t.Errorf("only kept %d", len(got))
	}
	loadMenuLinks("../../web/en/templates")
	css := string(sc.hideCSS())
	for _, href := range []string{"/en/opinion", "/en/news/politics", "/en/life-living", "/en/lifestyle/fashion", "/en/ds/my-dhaka"} {
		if !strings.Contains(css, `li:has(> a[href="`+href+`"])`) {
			t.Errorf("menu rules do not hide %s", href)
		}
	}
	if !strings.Contains(css, `li.has-submenu:not(:has(`) || !strings.Contains(css, "display: none") {
		t.Errorf("menu rules do not hide an entry none of whose sub-entries is shown")
	}
	for _, href := range []string{"/en/sports", "/en/news/education", "/en/news", "/en/youth", "/en/sports/more-sports/tennis", "/en/youth/careers"} {
		if strings.Contains(css, `li:has(> a[href="`+href+`"])`) {
			t.Errorf("menu rules hide %s", href)
		}
	}
	none := newScope("")
	if none.on() || !none.allows("opinion", "views") || none.hideCSS() != "" || len(none.only(list)) != 3 {
		t.Errorf("no choice must show everything")
	}
}

// With a choice, the pages name it under the menu, with the way to change
// it or show everything, and hide the menu's other sections; a section
// outside it says so.
func TestPagesShowTheChoice(t *testing.T) {
	sc := newScope("sports")
	all := sampleStories()
	home := draw(t, "en_home.html", map[string]any{"Blocks": fillHome(pageBlocks["home"], all),
		"Topics": sc.names(), "TopicsCSS": sc.hideCSS(), "Here": "/en/"})
	for _, want := range []string{"en-topics-bar", "Your topics: <b>Sports</b>", `action="/topics"`, `name="next" value="/en/"`, "/topics?next=%2fen%2f", `li:has(> a[href="/en/opinion"])`} {
		if !strings.Contains(home, want) {
			t.Errorf("home with a choice lacks %q", want)
		}
	}
	plain := draw(t, "en_home.html", map[string]any{"Blocks": fillHome(pageBlocks["home"], all)})
	if strings.Contains(plain, "en-topics-bar") || strings.Contains(plain, "li:has(") {
		t.Errorf("home with no choice changed")
	}
	sec, _ := findSection("opinion")
	out := draw(t, "en_section.html", map[string]any{"Title": "Opinion", "Href": "/en/opinion", "Section": sec, "NotChosen": true})
	if !strings.Contains(out, "not among your chosen topics") || !strings.Contains(out, "/topics?next=%2fen%2fopinion") {
		t.Errorf("a section outside the choice does not say so")
	}
}
