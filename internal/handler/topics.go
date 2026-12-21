package handler

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"bangla-news-aggregator/internal/domain"
)

// A reader's choice of categories ("পছন্দের বিষয়"), kept in their own
// browser (a cookie: no sign-in). With one, every list the portal shows —
// the front page, সর্বশেষ, the most read, search and its suggestions, the
// masthead's newest, an article page's related and latest stories — holds
// only stories of those categories, and the menu only those categories. A
// story opened by its own link is shown still (the reader asked for it); a
// category page outside the choice says so. With none, the portal is as it
// was.

const (
	topicsCookie      = domain.TopicsCookie      // the chosen categories, comma-separated (the English portal reads it too)
	topicsAskedCookie = domain.TopicsAskedCookie // the first visit's question answered or put aside
	topicsMaxAge      = 365 * 24 * 60 * 60
)

// topicOrder is every category a reader may choose, in the menu's order.
var topicOrder = domain.TopicOrder

// Topics is a reader's choice of categories; none is every category.
type Topics struct {
	Keys []string // in topicOrder
}

// parseTopics reads a choice: known categories only, each once, in
// topicOrder.
func parseTopics(raw string) Topics { return Topics{Keys: domain.ParseTopics(raw)} }

// topicsOf is the choice the request's browser keeps.
func topicsOf(c *gin.Context) Topics {
	raw, err := c.Cookie(topicsCookie)
	if err != nil {
		return Topics{}
	}
	return parseTopics(raw)
}

// Any tells whether the reader chose at all.
func (t Topics) Any() bool { return len(t.Keys) > 0 }

// Shows tells whether stories of a category are shown.
func (t Topics) Shows(cat string) bool {
	if len(t.Keys) == 0 {
		return true
	}
	for _, k := range t.Keys {
		if k == cat {
			return true
		}
	}
	return false
}

// Filter is the choice as the lists take it: "" for every category.
func (t Topics) Filter() string { return strings.Join(t.Keys, ",") }

// only keeps the stories of the chosen categories.
func (t Topics) only(list []domain.Article) []domain.Article {
	if !t.Any() {
		return list
	}
	out := make([]domain.Article, 0, len(list))
	for _, a := range list {
		if t.Shows(a.Category) {
			out = append(out, a)
		}
	}
	return out
}

// shows is Topics.Shows for the templates: a page that passes no choice
// shows every category.
func shows(t any, cat string) bool {
	if tt, ok := t.(Topics); ok {
		return tt.Shows(cat)
	}
	return true
}

// topicNames are the chosen categories' names, for the masthead's line ("" for none).
func topicNames(t any) string {
	tt, ok := t.(Topics)
	if !ok {
		return ""
	}
	names := make([]string, len(tt.Keys))
	for i, k := range tt.Keys {
		names[i] = categoryLabel(k)
	}
	return strings.Join(names, ", ")
}

// TopicOption is a category the reader may choose. When they are asked
// (the front page's own page, a first visit's box) none is checked: they
// pick every time. Where they go to change their choice (/topics: "পছন্দ
// বদলান", "পছন্দের বিষয়") the choice so far is checked.
type TopicOption struct {
	Key, Label string
	Stories    int64
	Chosen     bool
}

// topicOptions are the categories a reader may choose: those with published
// stories (one of chosen stays, should it have none now), in topicOrder,
// those of chosen checked. The counts are read again every ten minutes.
func (h *PublicHandler) topicOptions(chosen Topics) []TopicOption {
	counts := h.storyCounts()
	var out []TopicOption
	for _, k := range topicOrder {
		mine := chosen.Any() && chosen.Shows(k)
		if counts[k] > 0 || mine {
			out = append(out, TopicOption{Key: k, Label: categoryLabel(k), Stories: counts[k], Chosen: mine})
		}
	}
	return out
}

// storyCounts are the categories' published stories, counted every ten
// minutes at most.
func (h *PublicHandler) storyCounts() map[string]int64 {
	h.topicMu.Lock()
	defer h.topicMu.Unlock()
	if h.topicCounts == nil || time.Since(h.topicAt) > 10*time.Minute {
		counts := map[string]int64{}
		for _, k := range topicOrder {
			if _, n, err := h.articleUC.List(1, 1, k, "published"); err == nil {
				counts[k] = n
			}
		}
		h.topicCounts, h.topicAt = counts, time.Now()
	}
	return h.topicCounts
}

// withTopics gives a page the reader's choice (the menu and the line under
// it show it) and, on a first visit, the question which categories they
// want (not when they went on without choosing: ?skip=1).
func (h *PublicHandler) withTopics(c *gin.Context, t Topics, data gin.H) gin.H {
	data["Topics"] = t
	if !t.Any() && c.Query("skip") == "" && !domain.IsBot(c.Request) {
		if _, err := c.Cookie(topicsAskedCookie); err != nil {
			data["AskTopics"] = true
			data["TopicOptions"] = h.topicOptions(Topics{})
			noStore(c)
		}
	}
	return data
}

// noStore keeps a page that asks the reader something out of every cache,
// the service worker's too (web/static/sw.js): offline it would show a
// question that cannot be answered.
func noStore(c *gin.Context) { c.Header("Cache-Control", "no-store") }

// fewStoriesUnder: a choice whose categories hold fewer published stories
// than this between them gives a short front page.
const fewStoriesUnder = 20

// fewStories is, for a choice whose categories hold few stories between
// them, how many (in Bangla digits): the line under the menu says so, and
// that choosing more fills the front page. "" otherwise, and for none: the
// page says there are none.
func (h *PublicHandler) fewStories(t Topics) string {
	if !t.Any() {
		return ""
	}
	counts := h.storyCounts()
	var n int64
	for _, k := range t.Keys {
		n += counts[k]
	}
	if n == 0 || n >= fewStoriesUnder {
		return ""
	}
	return toBanglaDigits(strconv.FormatInt(n, 10))
}

// TopicsPage is where a reader changes their categories (GET /topics: the
// menu's "পছন্দের বিষয়", the line's "পছন্দ বদলান"), their choice so far
// checked; ?next= the page to go back to (a category page outside the
// choice links here).
func (h *PublicHandler) TopicsPage(c *gin.Context) {
	t := topicsOf(c)
	next := ""
	if n := c.Query("next"); n != "" {
		next = localPath(n)
	}
	noStore(c)
	c.HTML(http.StatusOK, "topics.html", gin.H{
		"Topics":       t,
		"TopicOptions": h.topicOptions(t),
		"HeaderNews":   h.headerNews(t),
		"Category":     "__topics",
		"Next":         next,
	})
}

// StartPage starts a reader over (GET /start): the categories first, then
// the portal. The choices made before, here and on the English portal, are
// cleared, so the English portal asks for its sections again when the
// reader goes there (its "English" link).
func (h *PublicHandler) StartPage(c *gin.Context) {
	clearTopics(c)
	h.startPage(c, Topics{})
}

// asksFirst tells whether the front page asks for the categories first, on
// a page of its own: whenever the reader comes into the portal by it (its
// address typed, a bookmark, another site's link), and on a first visit
// (no choice, the question not answered);
// not when they come from the portal's own pages (its logo, the choice
// just saved). ?skip=1 shows the front page whatever: a browser that keeps
// no cookies is not stuck.
func asksFirst(c *gin.Context, t Topics) bool {
	if c.Query("skip") != "" || domain.IsBot(c.Request) { // crawlers and link previews: the front page
		return false
	}
	if domain.Entering(c.Request) {
		return true
	}
	if t.Any() {
		return false
	}
	_, err := c.Cookie(topicsAskedCookie)
	return err != nil
}

// putAside keeps the question put aside when the reader went on to the
// front page without choosing (?skip=1), for a month, as the first visit's
// "পরে" does: the portal's own pages do not ask again.
func putAside(c *gin.Context) {
	if _, err := c.Cookie(topicsAskedCookie); err == nil {
		return
	}
	secure := c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https"
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(topicsAskedCookie, "1", 30*24*60*60, "/", "", secure, false)
}

// startPage asks for the categories, none checked (a way on keeps the
// choice t); saving shows the front page of those.
func (h *PublicHandler) startPage(c *gin.Context, t Topics) {
	noStore(c)
	c.HTML(http.StatusOK, "topics.html", gin.H{
		"Topics":       t,
		"TopicOptions": h.topicOptions(Topics{}),
		"HeaderNews":   h.headerNews(t),
		"Category":     "__topics",
		"Next":         "/",
		"Start":        true,
	})
}

// clearTopics forgets a reader's choices, on both portals, and their
// answers to the first visit's questions.
func clearTopics(c *gin.Context) {
	secure := c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https"
	c.SetSameSite(http.SameSiteLaxMode)
	for _, name := range []string{topicsCookie, topicsAskedCookie, domain.TopicsEnCookie, domain.TopicsEnAskedCookie} {
		c.SetCookie(name, "", -1, "/", "", secure, name == topicsCookie || name == domain.TopicsEnCookie)
	}
}

// SaveTopics keeps a reader's choice (POST /topics): the categories checked
// ("cat", any number), or, with "all" or none checked, every category; then
// shows the page "next" names, one of this site's own (the English
// portal's line sends its readers back there), else the front page. A form
// of another site's may not change it.
func (h *PublicHandler) SaveTopics(c *gin.Context) {
	if !fromThisSite(c) {
		c.String(http.StatusForbidden, "forbidden")
		return
	}
	secure := c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https"
	c.SetSameSite(http.SameSiteLaxMode)
	t := parseTopics(strings.Join(c.PostFormArray("cat"), ","))
	if c.PostForm("all") != "" || !t.Any() {
		c.SetCookie(topicsCookie, "", -1, "/", "", secure, true)
	} else {
		c.SetCookie(topicsCookie, t.Filter(), topicsMaxAge, "/", "", secure, true)
	}
	c.SetCookie(topicsAskedCookie, "1", topicsMaxAge, "/", "", secure, false)
	next := c.PostForm("next")
	if next == "" {
		next = formPage(c)
	}
	c.Redirect(http.StatusSeeOther, localPath(next))
}

// formPage is the page of this site's own a form without "next" was sent
// from (its Referer): the first visit's box and the line's "সব খবর দেখুন"
// are on every page, and the reader stays where they were (a story they
// came to read). Not /topics or /start themselves: the front page then.
func formPage(c *gin.Context) string {
	u, err := url.Parse(c.GetHeader("Referer"))
	if err != nil || u.Host != c.Request.Host || u.Path == "/topics" || u.Path == "/start" {
		return "/"
	}
	return u.RequestURI()
}

// localPath is p when it is a path of this site's own, else the front page.
func localPath(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") {
		return "/"
	}
	return p
}

// fromThisSite tells whether a form was sent from this site's own pages:
// the browser's Origin, else its Referer, names this host. (A browser that
// sends neither may: a reader's choice of categories is no harm to change.)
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

// without drops from list the stories shown already.
func without(list, shown []domain.Article) []domain.Article {
	seen := make(map[uuid.UUID]bool, len(shown))
	for _, a := range shown {
		seen[a.ID] = true
	}
	out := make([]domain.Article, 0, len(list))
	for _, a := range list {
		if !seen[a.ID] {
			out = append(out, a)
		}
	}
	return out
}

// fillUp is list with, up to n, the stories of more it lacks (not skip).
func fillUp(list, more []domain.Article, skip uuid.UUID, n int) []domain.Article {
	out := append([]domain.Article(nil), list...) // (list's array is left as it was)
	have := map[uuid.UUID]bool{skip: true}
	for _, a := range out {
		have[a.ID] = true
	}
	for _, a := range more {
		if len(out) >= n {
			break
		}
		if !have[a.ID] {
			have[a.ID] = true
			out = append(out, a)
		}
	}
	return out
}
