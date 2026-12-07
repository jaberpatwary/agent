package english

import (
	"html/template"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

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
	here  bool // chosen among this portal's sections (en_topics), not on the Bangla site
}

// scopeOf is the choice the request's browser keeps: the one made here
// ("all": every story here), else the Bangla site's.
func scopeOf(c *gin.Context) scope {
	if raw, err := c.Cookie(enTopicsCookie); err == nil && raw != "" {
		if raw == enTopicsAll {
			return scope{here: true}
		}
		if sc := newEnScope(raw); sc.on() {
			return sc
		}
	}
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
		if sc.here {
			names[i] = sectionLabel(k)
		}
	}
	return strings.Join(names, ", ")
}

// --- the choice made here -------------------------------------------------------

// A reader of the English portal chooses among its own sections, as one of
// the Bangla portal among its categories: on a first visit, and whenever
// they come over from the Bangla site (its "English" link, ?from=bn) with
// no choice made here, they are asked (a Bangla choice checks its
// sections); /en/topics changes it. It holds here before the Bangla one;
// "all" shows every story here, whatever was chosen there.
const (
	enTopicsCookie      = domain.TopicsEnCookie      // the chosen sections, comma-separated, or "all"
	enTopicsAskedCookie = domain.TopicsEnAskedCookie // the first visit's question answered or put aside
	enTopicsAll         = "all"
	enTopicsMaxAge      = 365 * 24 * 60 * 60
)

// enTopicOrder is the sections a reader may choose here, in the menu's order.
var enTopicOrder = []string{"news", "opinion", "business", "sports", "lifestyle", "culture", "slow-reads", "youth", "ds"}

// enPairs is what a section chosen here stands for: its stories, and those
// its page shows besides (the youth page education news, Ds+ slow reads:
// site.stories).
func enPairs(sec string) []pair {
	switch sec {
	case "youth":
		return []pair{{"youth", ""}, {"news", "education"}}
	case "ds":
		return []pair{{"ds", ""}, {"slow-reads", ""}}
	}
	return []pair{{sec, ""}}
}

// parseEnTopics reads a choice made here: known sections only, each once, in
// the menu's order.
func parseEnTopics(raw string) []string {
	want := map[string]bool{}
	for _, k := range strings.Split(raw, ",") {
		want[strings.TrimSpace(k)] = true
	}
	var out []string
	for _, k := range enTopicOrder {
		if want[k] {
			out = append(out, k)
		}
	}
	return out
}

func newEnScope(raw string) scope {
	sc := scope{here: true}
	for _, k := range parseEnTopics(raw) {
		sc.keys = append(sc.keys, k)
		sc.pairs = append(sc.pairs, enPairs(k)...)
	}
	return sc
}

// bnSection is the section here a Bangla category is mostly found in: a
// Bangla choice checks them when the reader is asked here.
var bnSection = map[string]string{"bangladesh": "news", "international": "news", "opinion": "opinion", "sports": "sports",
	"business": "business", "entertainment": "culture", "lifestyle": "lifestyle", "technology": "news", "literature": "culture",
	"education": "youth", "environment": "news", "explainer": "slow-reads", "analysis": "slow-reads"}

// chosenHere are the sections to check when the reader is asked: those
// chosen here (none for all the news), else those of their Bangla choice.
func chosenHere(c *gin.Context) map[string]bool {
	out := map[string]bool{}
	if raw, err := c.Cookie(enTopicsCookie); err == nil && raw != "" {
		for _, k := range parseEnTopics(raw) {
			out[k] = true
		}
		return out
	}
	if raw, err := c.Cookie(domain.TopicsCookie); err == nil {
		for _, k := range domain.ParseTopics(raw) {
			out[bnSection[k]] = true
		}
	}
	return out
}

// TopicOption is a section a reader may choose here.
type TopicOption struct {
	Key, Label, Count string
	Chosen            bool
}

// topicOptions are the sections with stories of their own (Ds+ has none: its
// page shows slow reads), a checked one besides, in the menu's order, each
// with the stories it would show; counted again every ten minutes.
func (s *site) topicOptions(chosen map[string]bool) []TopicOption {
	s.topicMu.Lock()
	if s.topicCounts == nil || time.Since(s.topicAt) > 10*time.Minute {
		counts := map[string]int64{}
		for _, k := range enTopicOrder {
			var shown, own int64
			s.listedIn(newEnScope(k)).Model(&Article{}).Count(&shown)
			s.listed().Model(&Article{}).Where("section = ?", k).Count(&own)
			counts[k], counts["own:"+k] = shown, own
		}
		s.topicCounts, s.topicAt = counts, time.Now()
	}
	counts := s.topicCounts
	s.topicMu.Unlock()
	var out []TopicOption
	for _, k := range enTopicOrder {
		if counts["own:"+k] > 0 || chosen[k] {
			out = append(out, TopicOption{Key: k, Label: sectionLabel(k), Count: thousands(counts[k]), Chosen: chosen[k]})
		}
	}
	return out
}

// thousands writes n as 6,599.
func thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// asksTopics tells whether a page asks the reader to choose, in a box over
// it: a first visit (no choice made here, no answer yet), unless they went
// on without choosing (?skip=1). The front page asks on a page of its own
// (asksFirst).
func asksTopics(c *gin.Context) bool {
	if raw, err := c.Cookie(enTopicsCookie); err == nil && raw != "" {
		return false
	}
	if c.Query("skip") != "" {
		return false
	}
	_, err := c.Cookie(enTopicsAskedCookie)
	return err != nil
}

// asksFirst tells whether the front page (/en/) asks for the sections
// first, on a page of its own: every time the reader comes from the Bangla
// site (its "English" link, ?from=bn) or into the portal by it (its address
// typed, a bookmark, another site's link), their choice so far checked, and
// on a first visit; not when they come from this portal's own pages (its
// logo, the choice just saved). ?skip=1 shows the front page whatever.
func asksFirst(c *gin.Context) bool {
	if c.Query("skip") != "" {
		return false
	}
	if c.Query("from") == "bn" || domain.Entering(c.Request) {
		return true
	}
	return asksTopics(c)
}

// startPage asks for the sections at the front page's address, the choice
// so far checked; saving shows the front page of those.
func (s *site) startPage(c *gin.Context) {
	s.render(c, http.StatusOK, "en_topics.html", map[string]any{
		"TopicOptions": s.topicOptions(chosenHere(c)),
		"Next":         "/en/",
		"Start":        true,
		"Canonical":    "/en/",
	})
}

// putAside keeps the question put aside when the reader went on to the
// front page without choosing (?skip=1), for a month, as "Later" does.
func putAside(c *gin.Context) {
	if _, err := c.Cookie(enTopicsAskedCookie); err == nil {
		return
	}
	secure := c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https"
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(enTopicsAskedCookie, "1", 30*24*60*60, "/", "", secure, false)
}

// here is the page's address without the Bangla link's ?from=bn or the
// start page's ?skip=1: the page to come back to.
func here(c *gin.Context) string {
	u := *c.Request.URL
	q := u.Query()
	q.Del("from")
	q.Del("skip")
	u.RawQuery = q.Encode()
	return u.RequestURI()
}

// topicsPage is where a reader chooses this portal's sections (GET
// /en/topics; ?next= the page to go back to).
func (s *site) topicsPage(c *gin.Context) {
	next := localPath(c.Query("next"), "/en/")
	if strings.HasPrefix(next, "/en/topics") {
		next = "/en/" // "My Topics" on this page itself
	}
	s.render(c, http.StatusOK, "en_topics.html", map[string]any{
		"TopicOptions": s.topicOptions(chosenHere(c)),
		"Next":         next,
		"Canonical":    "/en/topics",
	})
}

// saveTopics keeps a reader's choice here (POST /en/topics): the sections
// checked ("sec", any number), or, with "all" or none checked, every story
// here; then the page "next" names, one of this site's own, else the front
// page. A form of another site's may not change it.
func (s *site) saveTopics(c *gin.Context) {
	if !fromThisSite(c) {
		c.String(http.StatusForbidden, "forbidden")
		return
	}
	secure := c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https"
	c.SetSameSite(http.SameSiteLaxMode)
	val := strings.Join(parseEnTopics(strings.Join(c.PostFormArray("sec"), ",")), ",")
	if c.PostForm("all") != "" || val == "" {
		val = enTopicsAll
	}
	c.SetCookie(enTopicsCookie, val, enTopicsMaxAge, "/", "", secure, true)
	c.SetCookie(enTopicsAskedCookie, "1", enTopicsMaxAge, "/", "", secure, false)
	c.Redirect(http.StatusSeeOther, localPath(c.PostForm("next"), "/en/"))
}

// fromThisSite tells whether a form was sent from this site's own pages:
// the browser's Origin, else its Referer, names this host. (A browser that
// sends neither may: a reader's choice is no harm to change.)
func fromThisSite(c *gin.Context) bool {
	from := c.GetHeader("Origin")
	if from == "" || from == "null" {
		from = c.GetHeader("Referer")
	}
	if from == "" {
		return true
	}
	u, err := url.Parse(from)
	return err == nil && u.Host == c.Request.Host
}

// localPath is p when it is a path of this site's own, else dflt.
func localPath(p, dflt string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") {
		return dflt
	}
	return p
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
