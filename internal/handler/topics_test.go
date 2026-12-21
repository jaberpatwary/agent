package handler

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"bangla-news-aggregator/internal/domain"
)

// A reader's choice keeps known categories only, each once, in the menu's
// order; the lists take it joined by commas.
func TestParseTopics(t *testing.T) {
	got := parseTopics("business, sports,unknown,sports,,bangladesh")
	if want := "bangladesh,sports,business"; got.Filter() != want {
		t.Fatalf("choice %q, want %q", got.Filter(), want)
	}
	if !got.Shows("sports") || got.Shows("opinion") || !got.Any() {
		t.Errorf("Shows/Any wrong for %v", got.Keys)
	}
	none := parseTopics("")
	if none.Any() || !none.Shows("opinion") || none.Filter() != "" {
		t.Errorf("no choice must show every category")
	}
	list := append(testArticles("sports", 2), testArticles("opinion", 2)...)
	if only := got.only(list); len(only) != 2 || only[0].Category != "sports" {
		t.Errorf("only kept %d stories", len(only))
	}
	if len(none.only(list)) != 4 {
		t.Errorf("no choice must keep every story")
	}
}

// With a choice, the menu lists the chosen categories only, the line under
// it names them, and no first-visit question is asked; without one the
// menu is as it was.
func TestTopicsInMenu(t *testing.T) {
	chosen := render(t, "index.html", gin.H{"Front": true, "Topics": parseTopics("sports,education"),
		"Cat": sections(map[string][]domain.Article{"sports": testArticles("sports", 4)}), "Articles": testArticles("sports", 5), "Page": 1})
	for _, want := range []string{`href="/?category=sports"`, `href="/?category=education"`, "ds-topics-bar", "খেলা, শিক্ষা", `action="/topics"`} {
		if !strings.Contains(chosen, want) {
			t.Errorf("page with a choice lacks %q", want)
		}
	}
	for _, not := range []string{`href="/?category=bangladesh"`, `href="/?category=opinion"`, `class="ds-topics-ask"`} {
		if strings.Contains(chosen, not) {
			t.Errorf("page with a choice has %q", not)
		}
	}
	plain := render(t, "index.html", gin.H{"Front": true, "Cat": sections(map[string][]domain.Article{}), "Articles": testArticles("bangladesh", 5), "Page": 1})
	if !strings.Contains(plain, `href="/?category=bangladesh"`) || strings.Contains(plain, "ds-topics-bar") || strings.Contains(plain, `href="/?category=education"`) {
		t.Errorf("page with no choice changed its menu")
	}
	asked := render(t, "index.html", gin.H{"Front": true, "Cat": sections(map[string][]domain.Article{}), "Articles": testArticles("bangladesh", 5), "Page": 1, "AskTopics": true,
		"TopicOptions": []TopicOption{{Key: "sports", Label: "খেলা", Stories: 22}, {Key: "business", Label: "বাণিজ্য", Stories: 20}}})
	for _, want := range []string{`class="ds-topics-ask"`, `name="cat" value="sports"`, "২২টি খবর", "data-topics-later", `name="all" value="1"`} {
		if !strings.Contains(asked, want) {
			t.Errorf("first visit lacks %q", want)
		}
	}
	if strings.Contains(asked, " checked") {
		t.Errorf("the first visit's question checks a category")
	}
	// The page where the reader changes the choice ("পছন্দ বদলান") checks
	// the choice so far, and only it.
	page := render(t, "topics.html", gin.H{"Topics": parseTopics("sports"),
		"TopicOptions": []TopicOption{{Key: "sports", Label: "খেলা", Stories: 3, Chosen: true}, {Key: "business", Label: "বাণিজ্য", Stories: 2}}})
	if !strings.Contains(page, `name="cat" value="sports" checked`) || !strings.Contains(page, `name="cat" value="business"><span>`) || !strings.Contains(page, `name="all"`) {
		t.Errorf("the choosing page lacks its form, or does not check the choice so far")
	}
	// Only the choosing page is given the choice: the questions are given
	// none. A chosen category stays offered, should it have no stories now.
	h := &PublicHandler{topicCounts: map[string]int64{"sports": 3, "business": 2}, topicAt: time.Now()}
	var checked []string
	for _, o := range h.topicOptions(parseTopics("sports,education")) {
		if o.Chosen {
			checked = append(checked, o.Key)
		}
	}
	if strings.Join(checked, ",") != "sports,education" {
		t.Errorf("the choosing page checks %v, want sports and education", checked)
	}
	for _, o := range h.topicOptions(Topics{}) {
		if o.Chosen {
			t.Errorf("a question checks %s", o.Key)
		}
	}
	not := render(t, "index.html", gin.H{"NotChosen": true, "Category": "opinion", "Topics": parseTopics("sports"), "Page": 1})
	if !strings.Contains(not, `href="/topics?next=%2f%3fcategory%3dopinion">পছন্দ বদলান`) {
		t.Errorf("a category outside the choice does not offer to change it, and come back")
	}
}

// /start forgets the choices on both portals and asks for the categories
// first, then shows the front page.
func TestStartOver(t *testing.T) {
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = httptest.NewRequest("GET", "http://localhost:8082/start", nil)
	clearTopics(ctx)
	got := strings.Join(w.Header()["Set-Cookie"], " | ")
	for _, name := range []string{"ds_topics=;", "ds_topics_asked=;", "ds_topics_en=;", "ds_topics_en_asked=;"} {
		if !strings.Contains(got, name) || strings.Count(got, "Max-Age=0") != 4 {
			t.Errorf("not cleared: %s in %s", name, got)
		}
	}
	page := render(t, "topics.html", gin.H{"Start": true, "Next": "/", "Topics": Topics{},
		"TopicOptions": []TopicOption{{Key: "sports", Label: "খেলা", Stories: 22}}})
	for _, want := range []string{"কোন বিষয়ের খবর দেখতে চান?", `name="next" value="/"`, `value="sports"`, "English-এ গেলে"} {
		if !strings.Contains(page, want) {
			t.Errorf("the start page lacks %q", want)
		}
	}
	if strings.Contains(page, `value="sports" checked`) {
		t.Errorf("the start page checks a category")
	}
}

// The front page asks for the categories first whenever the reader comes
// into the portal by it (its address typed, a bookmark, another site's
// link) and on a first visit; not from the portal's own pages once a
// choice is made or the question answered, nor with ?skip=1.
func TestFrontPageAsksFirst(t *testing.T) {
	for _, c := range []struct {
		target, cookies, site, referer string
		asks                           bool
	}{
		{"/", "", "", "", true},
		{"/", "ds_topics=sports", "none", "", true},
		{"/", "ds_topics=sports", "cross-site", "", true},
		{"/", "ds_topics=sports", "same-site", "", true},
		{"/", "ds_topics=sports", "same-origin", "", false},
		{"/", "ds_topics_asked=1", "same-origin", "", false},
		{"/", "", "same-origin", "", true},
		{"/", "ds_topics_en=sports", "same-origin", "", true},
		{"/", "ds_topics=sports", "", "http://localhost:8082/news/1", false},
		{"/", "ds_topics=sports", "", "https://www.google.com/", true},
		{"/", "ds_topics=sports", "", "", true},
		{"/?skip=1", "", "none", "", false},
	} {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest("GET", "http://localhost:8082"+c.target, nil)
		if c.cookies != "" {
			ctx.Request.Header.Set("Cookie", c.cookies)
		}
		if c.site != "" {
			ctx.Request.Header.Set("Sec-Fetch-Site", c.site)
		}
		if c.referer != "" {
			ctx.Request.Header.Set("Referer", c.referer)
		}
		if got := asksFirst(ctx, topicsOf(ctx)); got != c.asks {
			t.Errorf("%s with %q, Sec-Fetch-Site %q, Referer %q: asks %v", c.target, c.cookies, c.site, c.referer, got)
		}
	}
	// A service worker that fetches the page for the browser
	// (fetch(event.request)) sends it as its own: same-origin, Sec-Fetch-Dest
	// empty, whatever the reader did; the Referer is still the browser's.
	for _, c := range []struct {
		referer string
		asks    bool
	}{
		{"", true},                              // the address typed, a bookmark
		{"https://www.google.com/", true},       // another site's link
		{"http://localhost:8082/topics", false}, // the choice just saved, a link of its own, a reload
	} {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest("GET", "http://localhost:8082/", nil)
		ctx.Request.Header.Set("Cookie", "ds_topics=sports; ds_topics_asked=1")
		ctx.Request.Header.Set("Sec-Fetch-Site", "same-origin")
		ctx.Request.Header.Set("Sec-Fetch-Mode", "navigate")
		ctx.Request.Header.Set("Sec-Fetch-Dest", "empty")
		if c.referer != "" {
			ctx.Request.Header.Set("Referer", c.referer)
		}
		if got := asksFirst(ctx, topicsOf(ctx)); got != c.asks {
			t.Errorf("by a service worker, Referer %q: asks %v", c.referer, got)
		}
	}
	// Crawlers and link previews keep no cookies and send no Sec-Fetch-Site:
	// they get the front page, not the question; a phone's browser does ask.
	for _, c := range []struct {
		ua   string
		asks bool
	}{
		{"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)", false},
		{"Mozilla/5.0 (Linux; Android 6.0.1; Nexus 5X Build/MMB29P) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Mobile Safari/537.36 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)", false},
		{"facebookexternalhit/1.1 (+http://www.facebook.com/externalhit_uatext.php)", false},
		{"WhatsApp/2.23.20.0", false},
		{"Slackbot-LinkExpanding 1.0 (+https://api.slack.com/robots)", false},
		{"Mozilla/5.0 (compatible; bingbot/2.0; +http://www.bing.com/bingbot.htm)", false},
		{"TelegramBot (like TwitterBot)", false},
		{"Mozilla/5.0 (Linux; Android 10; CUBOT X30) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Mobile Safari/537.36", true},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36", true},
	} {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest("GET", "http://localhost:8082/", nil)
		ctx.Request.Header.Set("User-Agent", c.ua)
		if got := asksFirst(ctx, topicsOf(ctx)); got != c.asks {
			t.Errorf("%q: asks %v", c.ua, got)
		}
		if got := (&PublicHandler{topicCounts: map[string]int64{}, topicAt: time.Now()}).withTopics(ctx, Topics{}, gin.H{})["AskTopics"] == true; got != c.asks {
			t.Errorf("%q: the first visit's box %v", c.ua, got)
		}
	}
	page := render(t, "topics.html", gin.H{"Start": true, "Next": "/", "TopicOptions": []TopicOption{{Key: "sports", Label: "খেলা", Stories: 22}}})
	if !strings.Contains(page, "<title>কোন বিষয়ের খবর দেখতে চান? |") {
		t.Errorf("the start page's title is not its question")
	}
	if !strings.Contains(page, `href="/?skip=1">না বেছে প্রথম পাতায় যান`) || strings.Contains(page, "noindex") {
		t.Errorf("the start page has no way to the front page without choosing, or is kept out of search")
	}
	again := render(t, "topics.html", gin.H{"Start": true, "Next": "/", "Topics": parseTopics("sports"),
		"TopicOptions": []TopicOption{{Key: "sports", Label: "খেলা", Stories: 22}, {Key: "business", Label: "বাণিজ্য", Stories: 20}}})
	for _, want := range []string{"আগের পছন্দ নিয়েই প্রথম পাতায় যান", `autocomplete="off"`} {
		if !strings.Contains(again, want) {
			t.Errorf("the start page, a choice made before, lacks %q", want)
		}
	}
	if strings.Contains(again, " checked") {
		t.Errorf("the start page checks the choice made before")
	}
	// Going on without choosing puts the question aside: the portal's own
	// pages do not ask again.
	w := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(w)
	ctx.Request = httptest.NewRequest("GET", "http://localhost:8082/?skip=1", nil)
	putAside(ctx)
	if got := w.Header().Get("Set-Cookie"); !strings.Contains(got, "ds_topics_asked=1;") {
		t.Errorf("skip set %q", got)
	}
	if data := (&PublicHandler{}).withTopics(ctx, Topics{}, gin.H{}); data["AskTopics"] != nil {
		t.Errorf("the front page reached by skipping asks again")
	}
}

// After saving, the reader goes back to a page of this site's own only.
func TestLocalPath(t *testing.T) {
	for in, want := range map[string]string{"/en/": "/en/", "/en/sports?page=2": "/en/sports?page=2", "": "/",
		"https://evil.example": "/", "//evil.example": "/", `/\evil.example`: "/", "en/": "/"} {
		if got := localPath(in); got != want {
			t.Errorf("localPath(%q) = %q, want %q", in, got, want)
		}
	}
}

// Only this site's own forms change the choice.
func TestFromThisSite(t *testing.T) {
	for _, c := range []struct {
		origin, referer string
		ok              bool
	}{
		{"http://localhost:8082", "", true},
		{"https://evil.example", "", false},
		{"null", "http://localhost:8082/topics", true},
		{"", "https://evil.example/page", false},
		{"", "", true},
	} {
		req := httptest.NewRequest("POST", "http://localhost:8082/topics", nil)
		if c.origin != "" {
			req.Header.Set("Origin", c.origin)
		}
		if c.referer != "" {
			req.Header.Set("Referer", c.referer)
		}
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = req
		if got := fromThisSite(ctx); got != c.ok {
			t.Errorf("origin %q referer %q: %v", c.origin, c.referer, got)
		}
	}
}

// A choice's blocks take the stories the top of the front page does not
// show; an article's related stories are filled up without itself.
func TestWithoutAndFillUp(t *testing.T) {
	list := testArticles("sports", 5)
	if got := without(list, list[:3]); len(got) != 2 || got[0].ID != list[3].ID {
		t.Errorf("without kept %d", len(got))
	}
	got := fillUp(list[:1], list, list[1].ID, 3)
	if len(got) != 3 || got[1].ID != list[2].ID || got[2].ID != list[3].ID {
		t.Errorf("fillUp gave %d stories", len(got))
	}
	if list[1].Category != "sports" || got[0].ID != list[0].ID || len(fillUp(nil, list, list[0].ID, 2)) != 2 {
		t.Errorf("fillUp changed its list")
	}
}

// Saving a choice from a form that names no page to go back to (the first
// visit's box, the line's "সব খবর দেখুন", on every page) goes back to the
// page it was sent from: a reader who came to read a story keeps it.
func TestSaveTopicsStaysOnPage(t *testing.T) {
	for _, c := range []struct{ next, referer, want string }{
		{"", "http://localhost:8082/article/123?x=1", "/article/123?x=1"},
		{"", "http://localhost:8082/?category=sports", "/?category=sports"},
		{"", "http://localhost:8082/topics", "/"},
		{"", "http://localhost:8082/start", "/"},
		{"", "https://example.com/article/123", "/"}, // (refused: another site's form)
		{"", "", "/"},
		{"/latest", "http://localhost:8082/article/123", "/latest"},
	} {
		w := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(w)
		form := "cat=sports"
		if c.next != "" {
			form += "&next=" + c.next
		}
		ctx.Request = httptest.NewRequest("POST", "http://localhost:8082/topics", strings.NewReader(form))
		ctx.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if c.referer != "" {
			ctx.Request.Header.Set("Referer", c.referer)
		}
		(&PublicHandler{}).SaveTopics(ctx)
		if c.referer == "https://example.com/article/123" {
			if w.Code != 403 {
				t.Errorf("another site's form: %d", w.Code)
			}
			continue
		}
		if got := w.Header().Get("Location"); got != c.want {
			t.Errorf("next %q from %q: goes to %q, want %q", c.next, c.referer, got, c.want)
		}
	}
}

// Every page differs by the reader's cookies: no shared cache may keep it.
// Style, scripts and photos are the same for all.
func TestPagesArePrivate(t *testing.T) {
	for p, shared := range map[string]bool{
		"/": false, "/en/": false, "/article/1": false, "/api/latest-check": false, "/topics": false,
		"/static/ds/swallow.css": true, "/en/static/en.css": true, "/img/a.jpg": true, "/sw.js": true, "/robots.txt": true,
	} {
		if sharedFile(p) != shared {
			t.Errorf("%s: shared %v", p, !shared)
		}
	}
}
