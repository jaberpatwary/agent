package english

import (
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"bangla-news-aggregator/internal/domain"
)

// A reader's choice of categories, made on the Bangla portal ("পছন্দের
// বিষয়", cookie domain.TopicsCookie), holds on the English portal too:
// each Bangla category stands for English sections and sub-sections
// (topicPairs). With a choice, every list of /en — the front page, a
// section's page, Today's News, search, the masthead's newest, a story's
// related and latest — holds only those stories; the menu shows only
// those sections, and a line under it names the choice. A story opened by
// its own link is shown still; a section outside the choice says so. The
// e-paper is as it was.

// pair is an English section and sub-section ("" is the whole section).
type pair struct{ section, sub string }

// topicPairs is what each Bangla category stands for here.
var topicPairs = map[string][]pair{
	"bangladesh": {{"news", "politics"}, {"news", "governance"}, {"news", "crime-justice"}, {"news", "accidents-and-fires"},
		{"news", "healthcare"}, {"ds", "my-dhaka"}, {"ds", "law-our-rights"}, {"ds", "investigative-stories"}},
	"international": {{"news", "world"}, {"slow-reads", "geopolitical-insights"}},
	"opinion":       {{"opinion", ""}},
	"sports":        {{"sports", ""}},
	"business":      {{"business", ""}, {"ds", "business-plus"}},
	"entertainment": {{"culture", "entertainment"}, {"culture", "tv-film"}, {"culture", "music"}, {"culture", "theatre-arts"}},
	"lifestyle":     {{"lifestyle", ""}},
	"technology":    {{"news", "technology"}, {"business", "startups"}},
	"literature":    {{"culture", "books-literature"}, {"culture", "heritage"}},
	"education":     {{"news", "education"}, {"youth", ""}},
	"environment":   {{"news", "environment"}},
	"explainer":     {{"slow-reads", "focus"}},
	"analysis":      {{"slow-reads", ""}, {"ds", "roundtables"}},
}

// topicTitles are the Bangla categories' names in English.
var topicTitles = map[string]string{"bangladesh": "Bangladesh", "international": "World", "opinion": "Opinion", "sports": "Sports",
	"business": "Business", "entertainment": "Entertainment", "lifestyle": "Lifestyle", "technology": "Tech & Startup",
	"literature": "Literature", "education": "Education", "environment": "Environment", "explainer": "Explainer", "analysis": "Analysis"}

// scope is a reader's choice as the English portal takes it; none is
// every story.
type scope struct {
	keys  []string
	pairs []pair
}

// scopeOf is the choice the request's browser keeps.
func scopeOf(c *gin.Context) scope {
	raw, err := c.Cookie(domain.TopicsCookie)
	if err != nil {
		return scope{}
	}
	return newScope(raw)
}

func newScope(raw string) scope {
	var sc scope
	for _, k := range domain.ParseTopics(raw) {
		if ps, ok := topicPairs[k]; ok {
			sc.keys = append(sc.keys, k)
			sc.pairs = append(sc.pairs, ps...)
		}
	}
	return sc
}

func (sc scope) on() bool { return len(sc.keys) > 0 }

// allows tells whether a story of a section and sub-section is shown.
func (sc scope) allows(section, sub string) bool {
	if !sc.on() {
		return true
	}
	for _, p := range sc.pairs {
		if p.section == section && (p.sub == "" || p.sub == sub) {
			return true
		}
	}
	return false
}

// allowsSection tells whether a section has stories shown at all.
func (sc scope) allowsSection(section string) bool {
	if !sc.on() {
		return true
	}
	for _, p := range sc.pairs {
		if p.section == section {
			return true
		}
	}
	return false
}

// where narrows a query of the stories to the choice.
func (sc scope) where(q *gorm.DB) *gorm.DB {
	if !sc.on() {
		return q
	}
	conds := make([]string, 0, len(sc.pairs))
	args := make([]any, 0, 2*len(sc.pairs))
	for _, p := range sc.pairs {
		if p.sub == "" {
			conds = append(conds, "section = ?")
			args = append(args, p.section)
		} else {
			conds = append(conds, "(section = ? AND sub = ?)")
			args = append(args, p.section, p.sub)
		}
	}
	return q.Where("("+strings.Join(conds, " OR ")+")", args...)
}

// only keeps the stories of the choice.
func (sc scope) only(list []Article) []Article {
	if !sc.on() {
		return list
	}
	out := make([]Article, 0, len(list))
	for _, a := range list {
		if sc.allows(a.Section, a.Sub) {
			out = append(out, a)
		}
	}
	return out
}

// names are the choice's names, for the line under the menu ("" for none).
func (sc scope) names() string {
	names := make([]string, len(sc.keys))
	for i, k := range sc.keys {
		names[i] = topicTitles[k]
	}
	return strings.Join(names, ", ")
}

// menuLinks are the /en/ addresses the menu links to (The Daily Star's own
// markup, chrome.html: some by other names, /en/life-living for
// lifestyle), read when the templates are; the sections' and
// sub-sections' own addresses are added.
var menuLinks []string

var menuHref = regexp.MustCompile(`href="(/en/[^"#?]+)"`)

// loadMenuLinks reads the menu's addresses from the templates in dir.
func loadMenuLinks(dir string) {
	seen := map[string]bool{}
	var out []string
	add := func(h string) {
		if !seen[h] {
			seen[h] = true
			out = append(out, h)
		}
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "chrome.html")); err == nil {
		for _, m := range menuHref.FindAllStringSubmatch(string(raw), -1) {
			add(m[1])
		}
	}
	for _, sec := range sections {
		add("/en/" + sec.Key)
		for _, sub := range sec.Subs {
			add("/en/" + sec.Key + "/" + sub.Key)
		}
	}
	menuLinks = out
}

// linkShown tells whether a menu address leads to stories of the choice;
// ok is false for an address no section's (the front page, Today's News).
// A third part names the sub-section, as the section page takes it
// (/en/sports/more-sports/tennis).
func (sc scope) linkShown(href string) (shown, ok bool) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(href, "/en/"), "/"), "/")
	sec, found := findSection(parts[0])
	if !found {
		return true, false
	}
	if len(parts) == 1 {
		return sc.allowsSection(sec.Key), true
	}
	key := parts[len(parts)-1]
	if sub, found := findSub(sec, key); found {
		key = sub.Key
	}
	return sc.allows(sec.Key, key), true
}

// hideCSS hides the menu's entries outside the choice, and an entry with
// sub-entries none of which is shown (Ds+ links to the Star's own site).
func (sc scope) hideCSS() template.CSS {
	if !sc.on() {
		return ""
	}
	var hide, show []string
	for _, href := range menuLinks {
		shown, ok := sc.linkShown(href)
		switch {
		case !ok:
		case shown:
			show = append(show, `a[href="`+href+`"]`)
		default:
			hide = append(hide, `li:has(> a[href="`+href+`"])`)
		}
	}
	css := ""
	if len(show) > 0 {
		hide = append(hide, `li.has-submenu:not(:has(`+strings.Join(show, ", ")+`))`)
		// (The main menu's separator follows an entry only while a shown entry
		// follows it: the hidden ones are still there, so :last-child is not.)
		css = "\n#block-swallow-main-menu > ul > li:not(:has(~ li :is(" + strings.Join(show, ", ") + ")))::after { display: none !important; }"
	}
	if len(hide) == 0 {
		return ""
	}
	return template.CSS(strings.Join(hide, ",\n") + " { display: none !important; }" + css)
}
