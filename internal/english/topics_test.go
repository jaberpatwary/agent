package english

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// A reader's choice made on the Bangla site holds here: each Bangla
// category stands for its English sections and sub-sections.
func TestScopeOfABanglaChoice(t *testing.T) {
	sc := newScope("sports,education,unknown")
	if !sc.on() || sc.here || sc.names() != "Sports, Education" {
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

// A choice made here, among this portal's sections: each stands for its
// stories and those its page shows; it holds before a Bangla choice, and
// "all" shows everything here.
func TestScopeOfAChoiceMadeHere(t *testing.T) {
	sc := newEnScope("youth,sports,bogus")
	if !sc.here || sc.names() != "Sports, Youth" {
		t.Fatalf("choice %v named %q", sc.keys, sc.names())
	}
	if !sc.allows("sports", "football") || !sc.allows("youth", "campus-life") || sc.allows("news", "education") || sc.allows("news", "politics") || sc.allowsSection("news") {
		t.Errorf("a section chosen here stands for its own stories only: youth for no news, sports for all sports")
	}
	loadMenuLinks("../../web/en/templates")
	youth := string(newEnScope("youth").hideCSS())
	for _, href := range []string{"/en/news", "/en/news/education", "/en/culture"} {
		if !strings.Contains(youth, `li:has(> a[href="`+href+`"])`) {
			t.Errorf("Youth chosen, the menu shows %s", href)
		}
	}
	for _, c := range []struct {
		cookies string
		want    string
		on      bool
	}{
		{"ds_topics_en=business; ds_topics=sports", "Business", true},
		{"ds_topics_en=all; ds_topics=sports", "", false},
		{"ds_topics=sports", "Sports", true},
		{"", "", false},
	} {
		ctx := testContext("GET", "/en/", c.cookies)
		got := scopeOf(ctx)
		if got.on() != c.on || got.names() != c.want {
			t.Errorf("cookies %q: on %v named %q", c.cookies, got.on(), got.names())
		}
	}
	// A page asks in a box over it on a first visit only.
	for _, c := range []struct {
		target, cookies string
		asks            bool
	}{
		{"/en/sports", "", true},
		{"/en/sports", "ds_topics_en_asked=1", false},
		{"/en/sports", "ds_topics_en=sports", false},
		{"/en/?skip=1", "", false},
	} {
		if got := asksTopics(testContext("GET", c.target, c.cookies)); got != c.asks {
			t.Errorf("%s with %q: asks %v", c.target, c.cookies, got)
		}
	}
	// The front page asks on a page of its own every time the reader comes
	// from the Bangla site or into the portal by it, and on a first visit;
	// not from this portal's own pages once answered, nor with ?skip=1.
	for _, c := range []struct {
		target, cookies, site string
		asks                  bool
	}{
		{"/en/?from=bn", "ds_topics_en=sports; ds_topics_en_asked=1", "same-origin", true},
		{"/en/?from=bn", "ds_topics_en=all; ds_topics=sports", "same-origin", true},
		{"/en/", "ds_topics_en=sports; ds_topics_en_asked=1", "none", true},
		{"/en/", "ds_topics_en=sports; ds_topics_en_asked=1", "cross-site", true},
		{"/en/", "ds_topics_en=sports; ds_topics_en_asked=1", "same-origin", false},
		{"/en/", "ds_topics_en_asked=1", "same-origin", false},
		{"/en/", "ds_topics=sports", "same-origin", true},
		{"/en/?skip=1", "", "none", false},
		{"/en/?skip=1&from=bn", "", "same-origin", false},
	} {
		ctx := testContext("GET", c.target, c.cookies)
		ctx.Request.Header.Set("Sec-Fetch-Site", c.site)
		if got := asksFirst(ctx); got != c.asks {
			t.Errorf("front page %s with %q, Sec-Fetch-Site %q: asks %v", c.target, c.cookies, c.site, got)
		}
	}
	// (a service worker's fetch of the page for the browser: its Referer says)
	for _, c := range []struct {
		referer string
		asks    bool
	}{{"", true}, {"http://localhost:8082/en/sports", false}} {
		ctx := testContext("GET", "/en/", "ds_topics_en=sports; ds_topics_en_asked=1")
		ctx.Request.Header.Set("Sec-Fetch-Site", "same-origin")
		ctx.Request.Header.Set("Sec-Fetch-Mode", "navigate")
		ctx.Request.Header.Set("Sec-Fetch-Dest", "empty")
		if c.referer != "" {
			ctx.Request.Header.Set("Referer", c.referer)
		}
		if got := asksFirst(ctx); got != c.asks {
			t.Errorf("front page by a service worker, Referer %q: asks %v", c.referer, got)
		}
	}
	// Crawlers and link previews get the pages, never the question.
	for _, ua := range []string{"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)", "facebookexternalhit/1.1", "WhatsApp/2.23.20.0", "Twitterbot/1.0"} {
		for _, target := range []string{"/en/", "/en/?from=bn", "/en/sports"} {
			ctx := testContext("GET", target, "")
			ctx.Request.Header.Set("User-Agent", ua)
			if asksFirst(ctx) || asksTopics(ctx) {
				t.Errorf("%s by %q: asks", target, ua)
			}
		}
	}
	if got := here(testContext("GET", "/en/sports?from=bn&page=2", "")); got != "/en/sports?page=2" {
		t.Errorf("here %q", got)
	}
	if got := here(testContext("GET", "/en/?skip=1", "")); got != "/en/" {
		t.Errorf("here %q", got)
	}
	if got := chosenHere(testContext("GET", "/en/topics", "ds_topics=sports%2Ceducation%2Centertainment")); len(got) != 0 {
		t.Errorf("a Bangla choice checks %v here: the reader picks this portal's sections themselves", got)
	}
	if got := chosenHere(testContext("GET", "/en/topics", "ds_topics_en=business%2Csports; ds_topics=opinion")); !got["business"] || !got["sports"] || len(got) != 2 {
		t.Errorf("a choice made here checks %v", got)
	}
	if got := chosenHere(testContext("GET", "/en/topics", "ds_topics_en=all; ds_topics=sports")); len(got) != 0 {
		t.Errorf("all the news, chosen here, checks %v", got)
	}
	// "My Topics" checks the choice made here (a chosen section stays
	// offered, should it have no stories of its own now); the questions,
	// given none, check nothing.
	s := &site{topicCounts: map[string]int64{"sports": 868, "own:sports": 868, "news": 6599, "own:news": 6599}, topicAt: time.Now()}
	var checked []string
	for _, o := range s.topicOptions(map[string]bool{"sports": true, "youth": true}) {
		if o.Chosen {
			checked = append(checked, o.Key)
		}
	}
	if strings.Join(checked, ",") != "sports,youth" {
		t.Errorf("My Topics checks %v, want sports and youth", checked)
	}
	for _, o := range s.topicOptions(nil) {
		if o.Chosen {
			t.Errorf("a question checks %s", o.Key)
		}
	}
	if thousands(6599) != "6,599" || thousands(57) != "57" || thousands(1234567) != "1,234,567" {
		t.Errorf("thousands")
	}
}

// Saving keeps the sections checked, or "all"; only this site's own forms
// may; the reader goes back to the page they came from.
func TestSaveTopics(t *testing.T) {
	s := &site{}
	for _, c := range []struct {
		form, origin, cookie, location string
		code                           int
	}{
		{"sec=sports&sec=business&next=%2Fen%2Fsports", "http://localhost:8082", "ds_topics_en=business%2Csports", "/en/sports", 303},
		{"all=1&next=%2Fen%2F", "http://localhost:8082", "ds_topics_en=all", "/en/", 303},
		{"next=https%3A%2F%2Fevil.example", "", "ds_topics_en=all", "/en/", 303},
		{"sec=sports", "https://evil.example", "", "", 403},
	} {
		w := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest("POST", "http://localhost:8082/en/topics", strings.NewReader(c.form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if c.origin != "" {
			req.Header.Set("Origin", c.origin)
		}
		ctx.Request = req
		s.saveTopics(ctx)
		if ctx.Writer.Status() != c.code || w.Header().Get("Location") != c.location {
			t.Errorf("%s: %d to %q", c.form, ctx.Writer.Status(), w.Header().Get("Location"))
		}
		if got := strings.Join(w.Header()["Set-Cookie"], " | "); c.cookie != "" && !strings.Contains(got, c.cookie+";") {
			t.Errorf("%s: cookies %s", c.form, got)
		}
	}
}

// With a choice, the pages name it under the menu, with the way to change
// it or show everything, and hide the menu's other sections; a section
// outside it says so; a first visit asks which sections.
func TestPagesShowTheChoice(t *testing.T) {
	sc := newScope("sports")
	all := sampleStories()
	home := draw(t, "en_home.html", map[string]any{"Blocks": fillHome(pageBlocks["home"], all),
		"Topics": sc.names(), "TopicsCSS": sc.hideCSS(), "Here": "/en/"})
	for _, want := range []string{"en-topics-bar", "Your topics: <b>Sports</b> (chosen on the Bangla site)", `action="/en/topics"`, `name="next" value="/en/"`, "/en/topics?next=%2fen%2f", `li:has(> a[href="/en/opinion"])`} {
		if !strings.Contains(home, want) {
			t.Errorf("home with a choice lacks %q", want)
		}
	}
	mine := draw(t, "en_home.html", map[string]any{"Blocks": fillHome(pageBlocks["home"], all), "Topics": "Sports", "TopicsHere": true, "Here": "/en/"})
	if !strings.Contains(mine, "Your topics: <b>Sports</b> — showing") {
		t.Errorf("a choice made here is not said to be the Bangla site's")
	}
	plain := draw(t, "en_home.html", map[string]any{"Blocks": fillHome(pageBlocks["home"], all), "Here": "/en/"})
	if strings.Contains(plain, "en-topics-bar") || strings.Contains(plain, "li:has(") || strings.Contains(plain, `class="en-topics-ask"`) {
		t.Errorf("home with no choice changed")
	}
	// "My Topics" opens the choice from every page, choice or none, in the
	// menu bar and in the menu on phones.
	for name, page := range map[string]string{"with a choice": home, "with none": plain} {
		if n := strings.Count(page, `<a href="/en/topics?next=%2fen%2f" class="en-topics-link">My Topics</a>`); n != 2 {
			t.Errorf("home %s has %d My Topics links, want 2", name, n)
		}
	}
	asked := draw(t, "en_home.html", map[string]any{"Blocks": fillHome(pageBlocks["home"], all), "AskTopics": true, "Here": "/en/",
		"TopicOptions": []TopicOption{{Key: "news", Label: "News", Count: "6,599"}, {Key: "sports", Label: "Sports", Count: "868"}}})
	for _, want := range []string{`class="en-topics-ask"`, `name="sec" value="news"`, `name="sec" value="sports"`, "6,599 stories", "data-en-topics-later", "Which news do you want to read?", `name="all" value="1" class="en-topics-later">Show all news`} {
		if !strings.Contains(asked, want) {
			t.Errorf("first visit lacks %q", want)
		}
	}
	// "My Topics" checks the choice so far, and only it.
	page := draw(t, "en_topics.html", map[string]any{"Next": "/en/sports",
		"TopicOptions": []TopicOption{{Key: "news", Label: "News", Count: "6,599"}, {Key: "sports", Label: "Sports", Count: "868", Chosen: true}}})
	if !strings.Contains(page, `name="sec" value="sports" checked`) || !strings.Contains(page, `name="sec" value="news"><span>`) || !strings.Contains(page, `name="all"`) || !strings.Contains(page, `name="next" value="/en/sports"`) || !strings.Contains(page, "noindex") {
		t.Errorf("the choosing page lacks its form, or does not check the choice so far")
	}
	// The front page's own page of the sections: asked first, nothing
	// checked (the reader picks every time), a way on keeping the choice.
	start := draw(t, "en_topics.html", map[string]any{"Start": true, "Next": "/en/", "Topics": "Sports", "Here": "/en/",
		"TopicOptions": []TopicOption{{Key: "news", Label: "News", Count: "6,599"}, {Key: "sports", Label: "Sports", Count: "868"}}})
	for name, p := range map[string]string{"the first visit's question": asked, "the start page": start} {
		if strings.Contains(p, " checked") {
			t.Errorf("%s checks a section", name)
		}
	}
	for _, want := range []string{"<h1 class=\"section-title\">Which news do you want to read?</h1>", `name="sec" value="sports"`, `name="next" value="/en/"`,
		`href="/en/?skip=1">Keep my topics and go to the front page`, `autocomplete="off"`, `class="en-topics-link">My Topics`} {
		if !strings.Contains(start, want) {
			t.Errorf("the start page lacks %q", want)
		}
	}
	if strings.Contains(start, "noindex") {
		t.Errorf("the start page, the front page's own address, is kept out of search")
	}
	sec, _ := findSection("opinion")
	out := draw(t, "en_section.html", map[string]any{"Title": "Opinion", "Href": "/en/opinion", "Section": sec, "NotChosen": true})
	if !strings.Contains(out, "not among your chosen topics") || !strings.Contains(out, "/en/topics?next=%2fen%2fopinion") {
		t.Errorf("a section outside the choice does not say so")
	}
}

func testContext(method, target, cookies string) *gin.Context {
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	u, _ := url.Parse("http://localhost:8082" + target)
	ctx.Request = httptest.NewRequest(method, u.String(), nil)
	if cookies != "" {
		ctx.Request.Header.Set("Cookie", cookies)
	}
	return ctx
}

// heads are the front page's headings in order: a block's title, or for a
// block of columns each column's.
func heads(blocks []Block) []string {
	var out []string
	for _, b := range blocks {
		if len(b.Cols) == 0 {
			out = append(out, b.Title)
			continue
		}
		for _, c := range b.Cols {
			out = append(out, c.Title)
		}
	}
	return out
}

// column is the stories of a block of columns' column i (its empty places
// left out).
func column(b Block, i int) []Article {
	per := len(b.S) / len(b.Cols)
	var out []Article
	for _, a := range b.S[i*per : (i+1)*per] {
		if a.ID != uuid.Nil {
			out = append(out, a)
		}
	}
	return out
}

func noStoryTwice(t *testing.T, blocks []Block) {
	t.Helper()
	seen := map[string]bool{}
	for _, b := range blocks {
		for _, a := range b.S {
			if a.ID == uuid.Nil {
				continue
			}
			if seen[a.ID.String()] {
				t.Errorf("%s shown twice", a.Title)
			}
			seen[a.ID.String()] = true
		}
	}
}

// With a choice of one section, the four columns right under the opening
// block are that section and its sub-sections, each under its name with its
// own stories; Feature, with no stories of its own, goes to the next
// sub-section; no story twice.
func TestHomeKeepsItsBlocksForAChoice(t *testing.T) {
	sec, _ := findSection("sports")
	var all []Article
	for i := 0; i < 120; i++ {
		all = append(all, story("sports", sec.Subs[i%len(sec.Subs)].Key, i, true))
	}
	blocks := fillHomeFor(pageBlocks["home"], all, newEnScope("sports").homeTopics())
	noStoryTwice(t, blocks)
	want := []string{"", "Sports", "Cricket", "Football", "More Sports", "Spotlight", "Tennis", "In Case You Missed It"}
	if got := heads(blocks); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("headings %q, want %q", got, want)
	}
	cols := blocks[1]
	if cols.Key != "en_home_2" || cols.Href != "/en/sports" || cols.Cols[1].Href != "/en/sports/cricket" {
		t.Errorf("columns: %s %s %s", cols.Key, cols.Href, cols.Cols[1].Href)
	}
	for i := 1; i < 4; i++ {
		got := column(cols, i)
		if len(got) != 5 {
			t.Errorf("column %s: %d stories", cols.Cols[i].Title, len(got))
		}
		for _, a := range got {
			if subLabel(a.Section, a.Sub) != cols.Cols[i].Title {
				t.Errorf("%s under %s", a.Title, cols.Cols[i].Title)
			}
		}
	}
	if plain := heads(fillHome(pageBlocks["home"], all)); strings.Join(plain, "|") != "|Spotlight|Sports|In Case You Missed It" {
		t.Errorf("with no choice: %q", plain)
	}
}

// With several sections chosen, one with many stories (News) does not
// crowd out the others: the opening blocks take each in turn, and every
// chosen section has a column under its name.
func TestHomeGivesEveryChosenSectionItsBlock(t *testing.T) {
	var news, business, sports []Article
	for i := 0; i < 120; i++ {
		news = append(news, story("news", "politics", i, true))
		business = append(business, story("business", "economy", 1000+i, true))
		sports = append(sports, story("sports", "cricket", 2000+i, true))
	}
	all := interleave([][]Article{news, business, sports})
	if len(all) != 360 || all[0].Section != "news" || all[1].Section != "business" || all[2].Section != "sports" {
		t.Fatalf("interleaved: %d, %s %s %s", len(all), all[0].Section, all[1].Section, all[2].Section)
	}
	blocks := fillHomeFor(pageBlocks["home"], all, newEnScope("news,business,sports").homeTopics())
	noStoryTwice(t, blocks)
	cols := blocks[1]
	if strings.Join(heads(blocks[1:2]), "|") != "News|Business|Sports|Politics" {
		t.Fatalf("columns %q", heads(blocks[1:2]))
	}
	for i, want := range []string{"news", "business", "sports"} {
		for _, a := range column(cols, i) {
			if a.Section != want {
				t.Errorf("%s under %s", a.Title, cols.Cols[i].Title)
			}
		}
	}
	count := map[string]int{}
	for _, b := range blocks {
		for _, a := range b.S {
			count[a.Section]++
		}
	}
	if blocks[len(blocks)-1].Title != "In Case You Missed It" || count["sports"] < 15 || count["business"] < 15 {
		t.Errorf("last block %q; stories by section: %v", blocks[len(blocks)-1].Title, count)
	}
}

// Whatever is chosen, no title is on the English front page twice, and
// each of the four columns is headed once, with The Daily Star's names
// when nothing is chosen.
func TestHomeNoTitleTwice(t *testing.T) {
	var all []Article
	i := 0
	for _, sec := range []string{"news", "opinion", "business", "sports", "lifestyle", "culture"} {
		s, _ := findSection(sec)
		for k := 0; k < 60; k++ {
			sub := ""
			if len(s.Subs) > 0 {
				sub = s.Subs[k%len(s.Subs)].Key
			}
			all = append(all, story(sec, sub, i, true))
			i++
		}
	}
	for _, sc := range []scope{newEnScope("sports"), newScope("sports"), newEnScope("opinion,sports"), newScope("bangladesh"),
		newEnScope("news,business,sports,lifestyle,culture"), newScope("bangladesh,international,entertainment")} {
		blocks := fillHomeFor(pageBlocks["home"], sc.only(all), sc.homeTopics())
		noStoryTwice(t, blocks)
		seen := map[string]bool{}
		for _, h := range heads(blocks) {
			if h != "" && seen[h] {
				t.Errorf("%v: %q twice", sc.keys, h)
			}
			seen[h] = true
		}
	}
	plain := fillHome(pageBlocks["home"], all)
	if got := strings.Join(heads(plain), "|"); got != "|Spotlight|Opinion|Business|Sports|Entertainment|Feature|In Case You Missed It" {
		t.Errorf("with no choice: %q", got)
	}
	home := draw(t, "en_home.html", map[string]any{"Blocks": plain})
	for _, h := range []string{"Opinion", "Business", "Sports", "Entertainment"} {
		if n := strings.Count(home, "> "+h+" </a>"); n != 1 {
			t.Errorf("%s headed %d times", h, n)
		}
	}
	if strings.Contains(home, "&nbsp;</h2>") {
		t.Error("an untitled column on the front page")
	}
}

// The chosen sections are the four columns right under the opening block,
// in the choice's order, each under its name; more than four, the others
// each have a block of their own after them.
func TestHomeChosenSectionsComeFirst(t *testing.T) {
	var all []Article
	for i := 0; i < 40; i++ {
		all = append(all, story("news", "politics", i, true), story("sports", "cricket", 100+i, true),
			story("culture", "music", 200+i, true), story("opinion", "views", 300+i, true),
			story("lifestyle", "travelogue", 400+i, true), story("business", "economy", 500+i, true))
	}
	blocks := fillHomeFor(pageBlocks["home"], all, newEnScope("news,opinion,sports,culture").homeTopics())
	if got := strings.Join(heads(blocks[:2]), "|"); got != "|News|Opinion|Sports|Culture" || blocks[1].Key != "en_home_2" {
		t.Fatalf("first: %q in %s", got, blocks[1].Key)
	}
	blocks = fillHomeFor(pageBlocks["home"], all, newEnScope("news,opinion,business,sports,lifestyle,culture").homeTopics())
	if got := strings.Join(heads(blocks[:4]), "|"); got != "|News|Opinion|Business|Sports|Lifestyle|Culture" {
		t.Fatalf("first: %q", got)
	}
	if blocks[2].S[0].Section != "lifestyle" || blocks[3].S[0].Section != "culture" {
		t.Errorf("own blocks: %s, %s", blocks[2].S[0].Section, blocks[3].S[0].Section)
	}
}

// A column with few stories keeps its places: the next column's stories
// are under the next column's name, on the page as in the block.
func TestHomeShortColumnKeepsItsPlaces(t *testing.T) {
	var all []Article
	for i := 0; i < 40; i++ {
		all = append(all, story("news", "politics", i, true))
	}
	all = append(all, story("youth", "campus-life", 100, true), story("youth", "campus-life", 101, true))
	for i := 0; i < 40; i++ {
		all = append(all, story("sports", "cricket", 200+i, true))
	}
	blocks := fillHomeFor(pageBlocks["home"], all, newEnScope("news,sports,youth").homeTopics())
	var cols Block
	for _, b := range blocks {
		if len(b.Cols) > 0 {
			cols = b
		}
	}
	if got := strings.Join(heads([]Block{cols}), "|"); !strings.HasPrefix(got, "News|Sports|Youth|") {
		t.Fatalf("columns %q", got)
	}
	if got := column(cols, 2); len(got) != 2 || got[0].Section != "youth" {
		t.Fatalf("youth column: %d stories", len(got))
	}
	html := draw(t, "en_home.html", map[string]any{"Blocks": []Block{cols}})
	youth := strings.Index(html, "> Youth </a>")
	if youth < 0 || strings.Index(html, "youth campus-life story 100") < youth || strings.Index(html, "sports cricket story") > youth {
		t.Errorf("the youth column's stories are not under its name")
	}
	if last := cols.Cols[3].Title; strings.Index(html, "> "+last+" </a>") < strings.Index(html, "youth campus-life story 101") {
		t.Errorf("%s is headed before the youth column ends", last)
	}
}
