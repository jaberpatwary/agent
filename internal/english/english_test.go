package english

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestClassifyReadsTheAddressThenTheHeadline(t *testing.T) {
	cases := []struct{ link, title, section, sub string }{
		{"https://www.thedailystar.net/news/bangladesh/politics/news/bnp-rally-4322481", "BNP plans rally", "news", "politics"},
		{"https://www.thedailystar.net/sports/cricket/news/tigers-win-1", "Tigers win", "sports", "cricket"},
		{"https://www.tbsnews.net/economy/stocks/dse-falls-123", "DSE falls", "business", "economy"},
		{"https://www.dhakatribune.com/world/asia/123/india-votes", "India votes", "news", "world"},
		{"https://en.prothomalo.com/opinion/editorial/abc", "Our view", "opinion", "editorial"},
		{"https://www.newagebd.net/post/film/322747/robert-pattinson-bond", "Pattinson is the new Bond", "culture", "tv-film"},
		{"https://www.observerbd.com/news/550000", "Fire guts 20 shops in Old Dhaka", "news", "accidents-and-fires"},
		{"https://www.observerbd.com/news/550001", "Court sentences two to death for murder", "news", "crime-justice"},
		{"https://www.observerbd.com/news/550002", "Litton's century keeps Tigers alive in ODI", "sports", "cricket"},
		{"https://www.observerbd.com/news/550003", "Adviser opens new bridge", "news", "governance"},
		// Party names are not football, and a protest is not a cricket Test.
		{"https://www.dhakatribune.com/bangladesh/nation/424829/awami-league-back", "Awami League back on Gopalganj streets despite security clampdown", "news", "politics"},
		{"https://www.thedailystar.net/bangladesh/local-news/4ryl7w040n", "Banned Awami League activists break into locked Tungipara office for meeting", "news", "politics"},
		{"https://www.dhakatribune.com/bangladesh/government-affairs/424896/zahed", "Zahed: Govt monitoring public servants with Awami League links", "news", "politics"},
		{"https://www.thedailystar.net/bangladesh/local-news/xu9rii0mod", "Workers halt operations at 2 Chittagong port terminals, stage protest", "news", "governance"},
		{"https://www.observerbd.com/news/550004", "Premier League: Arsenal score late goals to go top", "sports", "football"},
		{"https://www.observerbd.com/news/550005", "Bangladesh name squad for first Test against India", "sports", "cricket"},
	}
	for _, c := range cases {
		sec, sub := classify(c.link, c.title)
		if sec != c.section || sub != c.sub {
			t.Errorf("%s %q => %s/%s, want %s/%s", c.link, c.title, sec, sub, c.section, c.sub)
		}
	}
}

func TestHeadlineWordsAreWholeWords(t *testing.T) {
	for _, c := range []struct {
		text, word string
		want       bool
	}{
		{" mass protest in dhaka ", "test", false},
		{" first test today ", "test", true},
		{" two goals in ten minutes ", "goal", true},
		{" used cars ", "us ", false},
		{" us sanctions ", "us ", true},
		{" two sentenced to death ", "sentenc*", true},
		{" washington talks ", "ton ", false},
		{" police arrested three ", "arrest", true},
		{" a great threat ", "eat", false},
	} {
		if got := hasWord(c.text, c.word); got != c.want {
			t.Errorf("hasWord(%q, %q) = %v", c.text, c.word, got)
		}
	}
}

func TestTheSameNewsIsPrintedOnce(t *testing.T) {
	a := story("news", "politics", 1, false)
	a.Title = "JCD and Chhatra Shakti activists assault five Jagannath University officials over alleged Awami League ties"
	b := story("news", "politics", 2, true)
	b.Title = "JCD, Chhatra Shakti activists assault five Jagannath University officials"
	c := story("news", "crime-justice", 3, true)
	c.Title = "Ziaul Ahsan, high-profile defendants produced at ICT in handcuffs and helmets"
	d := story("news", "crime-justice", 4, false)
	d.Title = "Ziaul Ahsan and high-profile suspects produced at ICT in handcuffs and helmets"
	e := story("news", "politics", 5, false)
	e.Title = "State Minister dismisses reports of Indian conditions for Hasina's return"
	f := story("news", "politics", 6, false)
	f.Title = "India yet to set formal conditions for Hasina's return, says Shama Obaed"
	got := dropRepeats([]Article{a, b, c, d, e, f})
	var titles []string
	for _, s := range got {
		titles = append(titles, s.Title)
	}
	if len(got) != 4 || got[0].ID != b.ID || got[1].ID != c.ID {
		t.Fatalf("kept %q", titles)
	}
}

func story(section, sub string, i int, rewritten bool) Article {
	a := Article{ID: uuid.New(), Title: fmt.Sprintf("%s %s story %d", section, sub, i), Summary: "A summary.",
		ImageURL: "/img/x.jpg", SourceName: "Dhaka Tribune", SourceURL: fmt.Sprintf("https://example.com/%s/%d", sub, i),
		Section: section, Sub: sub, Rewritten: rewritten, PublishedAt: time.Now().Add(-time.Duration(i) * time.Minute), CreatedAt: time.Now()}
	if rewritten {
		a.Content = "<p>First paragraph.</p><p>Second paragraph.</p>"
	}
	return a
}

func sampleStories() []Article {
	var out []Article
	i := 0
	for _, s := range sections {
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
var tuesday = time.Date(2026, 11, 17, 0, 0, 0, 0, dhaka)

func TestEditionPutsEachStoryOnOnePage(t *testing.T) {
	pages := layoutEdition(sampleStories(), tuesday)
	if len(pages) < 8 || pages[0].Name != "Front" {
		t.Fatalf("pages = %+v", pages)
	}
	// The Dhaka Edition ends with its Back page; the supplements follow it.
	back, supp := -1, -1
	seen := map[string]bool{}
	for i, p := range pages {
		if p.No != i+1 {
			t.Fatalf("page %d numbered %d", i+1, p.No)
		}
		if p.Group == "" && p.Name == "Back" {
			back = i
		}
		if p.Group != "" && supp < 0 {
			supp = i
		}
		if p.Group == "" && supp >= 0 {
			t.Fatalf("Dhaka Edition page %q after a supplement", p.Name)
		}
		for _, id := range p.Stories {
			if seen[id] {
				t.Fatalf("%s is on two pages", id)
			}
			seen[id] = true
		}
	}
	if back < 0 || supp != back+1 || pages[supp].Name != "BizFront" {
		t.Fatalf("Back at %d, first supplement page at %d: %+v", back, supp, pages)
	}
}

func tpl(t *testing.T) *template.Template {
	t.Helper()
	return template.Must(template.New("").Funcs(funcs()).ParseGlob("../../web/en/templates/*.html"))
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
	home := draw(t, "en_home.html", map[string]any{"Blocks": fillHome(pageBlocks["home"], all)})
	for _, want := range []string{"news-section-layout-40", "Top News", "/en/article/", "/en/static/swallow.css", "site-nav-header", "/epaper", "site-footer"} {
		if !strings.Contains(home, want) {
			t.Errorf("home lacks %q", want)
		}
	}
	for key, specs := range pageBlocks {
		sec, ok := findSection(key)
		if !ok {
			sec = sections[0]
		}
		blocks := fillSection(specs, all, sec.Label, "/en/"+sec.Key, sec, key == "sub")
		out := draw(t, "en_section.html", map[string]any{"Title": sec.Label, "Href": "/en/" + sec.Key, "Blocks": blocks, "List": all[:5], "Page": 1, "HasMore": true})
		for _, sp := range specs {
			if !strings.Contains(out, fmt.Sprintf("-layout-%d", sp.Layout)) {
				t.Errorf("%s page lacks layout %d", key, sp.Layout)
			}
		}
		if !strings.Contains(out, "data-next") {
			t.Errorf("%s page has no Load More", key)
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

func TestEPaperDraws(t *testing.T) {
	all := sampleStories()
	pages := layoutEdition(all, tuesday)
	byID := map[string]Article{}
	for _, a := range all {
		byID[a.ID.String()] = a
	}
	drawn, groups, main := drawPages("2026-11-17", pages, byID)
	data := map[string]any{"Date": "2026-11-17", "Day": tuesday,
		"Pages": drawn, "Groups": groups, "Page": 1, "View": 2, "Dates": []string{"2026-11-17", "2026-11-16"},
		"BanglaDate": banglaDate(tuesday), "PageCount": main, "Ticker": all[:3]}
	out := draw(t, "en_epaper.html", data)
	for _, want := range []string{"np-front", "Journalism Without Fear or Favour", "DHAKA TUESDAY NOVEMBER 17, 2026", "AGRAHAYAN 2, 1433 BS",
		"data-story=", `<template id="st-`, "Dhaka Edition", `value="2026-11-17"`, "YOUR RIGHT", "REGD. NO. DA 781", "VOL. XXXVI NO. 293",
		"JAMADIUS SANI 6, 1448 HIJRI", "PLUS LIFE STYLE: TK 15.00", "PHOTO: COLLECTED", "SEE PAGE 2 COL", "FROM PAGE 1", "np-k-photo", "np-k-jump",
		`class="np-folio"`, "/en/static/emblem.svg", `class="np-bizmast"`, "FOUNDER EDITOR:", "EDITOR &amp; PUBLISHER:", "ARTS &amp; ENTERTAINMENT",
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

func TestLongStoryGetsAPullQuote(t *testing.T) {
	long := "<p>The minister spoke at the event in Dhaka yesterday.</p><p>He said the plan was ready.</p>" +
		"<p>Dr. Rahman, who chairs the committee, attended. \"We will finish the new bridge before the monsoon begins next year,\" he told reporters at the site.</p>" +
		"<p>Work started in 2024 at a cost of Tk 1.5 crore.</p><p>Officials expect traffic to ease.</p>"
	out := string(withPull(long))
	at := strings.Index(out, `<blockquote class="np-pull">`)
	if at < 0 {
		t.Fatalf("no pull quote in %s", out)
	}
	if at != strings.Index(long, "<p>Dr.") {
		t.Errorf("pull quote not after the second paragraph: %s", out)
	}
	if !strings.Contains(out, "&#34;We will finish the new bridge before the monsoon begins next year,&#34; he told reporters at the site.</blockquote>") {
		t.Errorf("pull quote is not the quoted sentence: %s", out)
	}
	if short := "<p>One.</p><p>Two.</p>"; string(withPull(short)) != short {
		t.Error("a short story got a pull quote")
	}
	if got := sentences("Dr. Rahman came. He left at 5.30 pm today. Then it rained."); len(got) != 3 {
		t.Errorf("sentences = %q", got)
	}
}

func TestOutletLogosAreNotPhotos(t *testing.T) {
	for _, u := range []string{"https://images.thedailystar.net/sites/default/files/uploads/2023/06/18/ds-logo-share.jpeg", "https://x.com/default-image.png"} {
		if !placeholderImage(u) {
			t.Errorf("%s taken for a photo", u)
		}
	}
	if placeholderImage("https://www.thedailystar.net/sites/default/files/styles/big_201/public/images/2026/11/16/rally.jpg") {
		t.Error("a real photo was taken for a logo")
	}
}

func TestPaidContentIsNotNews(t *testing.T) {
	if !advertorial("Promotional Content: Shah Cement launches Water Shield") {
		t.Error("promotional content taken for news")
	}
	if advertorial("Cement exports rise 12%") {
		t.Error("a news headline taken for an advert")
	}
}

func TestThinPagesAreLeftOut(t *testing.T) {
	var all []Article
	for i := 0; i < 12; i++ {
		all = append(all, story("news", "politics", i, true))
	}
	all = append(all, story("sports", "cricket", 20, true), story("sports", "football", 21, true))
	pages := layoutEdition(all, tuesday)
	for _, p := range pages {
		if p.Name == "Sport" {
			t.Fatalf("a Sports page with %d stories was laid out", len(p.Stories))
		}
	}
	total := 0
	for _, p := range pages {
		total += len(p.Stories)
	}
	if total != len(all) {
		t.Fatalf("%d of %d stories placed: the thin page's stories must go to a later page", total, len(all))
	}
}

// The page plans: every day has a front page, and a story that goes on
// points at a box kept for its rest that points back.
func TestPrintLayouts(t *testing.T) {
	printDays := allPrintDays()
	if len(printDays) < 7 {
		t.Fatalf("%d days of page plans", len(printDays))
	}
	weekdays := map[int]bool{}
	for _, d := range printDays {
		weekdays[d.Weekday] = true
		front := d.Eds[0].Pages[0]
		if d.Eds[0].Name != "Dhaka Edition" || front.Title != "FRONT" || front.capacity() < 4 || front.W != 1008 {
			t.Errorf("%s: front page %+v", d.Date, front.Title)
		}
		jumps := 0
		for ei, e := range d.Eds {
			for _, p := range e.Pages {
				for bi, b := range p.Boxes {
					if b.X < 0 || b.Y < 0 || b.X+b.W > p.W || b.Y+b.H > p.H {
						t.Errorf("%s page %d box %d off the page", d.Date, p.No, bi)
					}
					if len(b.To) != 2 {
						continue
					}
					to, ok := printPageByKey(layoutKey(d, ei, b.To[0]))
					if !ok || b.To[1] >= len(to.Boxes) {
						continue
					}
					if j := to.Boxes[b.To[1]]; j.Kind == "jump" {
						jumps++
						if len(j.From) != 2 || j.From[0] != p.No || j.From[1] != bi {
							t.Errorf("%s: jump %v does not point back to page %d box %d", d.Date, j.From, p.No, bi)
						}
					}
				}
			}
		}
		if jumps == 0 {
			t.Errorf("%s: no story goes on to another page", d.Date)
		}
	}
	if len(weekdays) != 7 {
		t.Errorf("plans for %d weekdays", len(weekdays))
	}
}

func TestFrontPageParticulars(t *testing.T) {
	if got := hijriDate(tuesday); got != "JAMADIUS SANI 6, 1448 HIJRI" {
		t.Errorf("hijri = %q", got)
	}
	if got := volNo(tuesday); got != "VOL. XXXVI NO. 293" {
		t.Errorf("vol = %q", got)
	}
	if got := paperDate(tuesday); got != "TUESDAY NOVEMBER 17, 2026" {
		t.Errorf("date = %q", got)
	}
	if got := jumpHead("MPs may get up to Tk 15cr to soothe constituents"); got != "MPs may get" {
		t.Errorf("jump head = %q", got)
	}
}

// A story box of the Star's e-paper read for its plan: heads, kicker, byline
// mark, a story's rest ("FROM PAGE 1") and where it goes on.
func TestStoryDetail(t *testing.T) {
	var s epStory
	s.Linked, s.Kicker = 42, " CITY "
	s.Content = append(s.Content, struct {
		Headlines []string `json:"Headlines"`
		Body      string   `json:"Body"`
	}{[]string{"NEW PAY SCALE ", "", "Minimum wage set"}, "<p>▌<b>STAFF</b></p><p>The rest, FROM PAGE 1 &amp; more.</p>"})
	d := storyDetail(s)
	if len(d.Heads) != 2 || d.Kicker != "CITY" || !d.Byline || !d.From || d.See || d.Linked != 42 || d.Chars < 20 {
		t.Errorf("detail %+v", d)
	}
}

// A paper whose pages are still going up is not taken for the day's plans.
func TestHalfUploadedPaperIsNotTaken(t *testing.T) {
	page := func(title string) mapPage {
		return mapPage{Title: title, W: 1008, H: 1548, Rects: []rect{{ID: 1, T: 2, X1: 35, Y1: 110, X2: 400, Y2: 600}}}
	}
	m := mapDay{Date: "26/11/2026", Eds: []mapEd{{Name: "Dhaka Edition"}}}
	for _, t := range []string{"FRONT", "NEWS", "CITY", "NEWS", "INTERNATIONAL"} {
		m.Eds[0].Pages = append(m.Eds[0].Pages, page(t))
	}
	if complete(m) {
		t.Error("five pages taken for a whole paper")
	}
	for _, t := range []string{"EDITORIAL", "OPINION", "ART&ENT", "NEWS", "SPORT", "BACK"} {
		m.Eds[0].Pages = append(m.Eds[0].Pages, page(t))
	}
	if !complete(m) {
		t.Error("the whole paper not taken")
	}
}

// The boxes grow over what the paper gave to advertisements, keeping a
// gutter; a box set over a bigger one keeps its place.
func TestStretchFillsTheAdvertisementsSpace(t *testing.T) {
	type r struct{ x, y, w, h int }
	boxes := []*r{{35, 110, 452, 590}, {509, 110, 463, 290}, {45, 300, 200, 120}}
	var g []*geom
	for _, b := range boxes {
		g = append(g, &geom{X: &b.x, Y: &b.y, W: &b.w, H: &b.h})
	}
	stretch(1008, 1548, 100, g)
	a, b, c := boxes[0], boxes[1], boxes[2]
	if b.y+b.h != 1548-36 || a.y+a.h != 1548-36 {
		t.Errorf("not grown to the foot: %+v %+v", *a, *b)
	}
	if a.x+a.w+22 > b.x {
		t.Errorf("no gutter: %+v %+v", *a, *b)
	}
	if *c != (r{45, 300, 200, 120}) {
		t.Errorf("the box set inside another moved: %+v", *c)
	}
}

func TestBanglaDate(t *testing.T) {
	cases := map[string]string{
		"2026-11-17": "Agrahayan 2, 1433 BS",
		"2026-04-14": "Boishakh 1, 1433 BS",
		"2026-12-16": "Poush 1, 1433 BS",
		"2027-03-15": "Falgun 30, 1433 BS", // 2028 is a leap year? no: Falgun 1433 falls in 2027, not leap
	}
	delete(cases, "2027-03-15")
	cases["2027-03-15"] = "Chaitra 1, 1433 BS" // Chaitra always starts on 15 March
	for in, want := range cases {
		d, _ := time.Parse("2006-01-02", in)
		if got := banglaDate(d); got != want {
			t.Errorf("%s => %q, want %q", in, got, want)
		}
	}
}

func TestOnlyThisComputerGetsTheInDesignButton(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost:8081": true, "127.0.0.1:8081": true, "[::1]:8081": true, "LOCALHOST": true, "localhost": true,
		"bangla-news-portal.onrender.com": false, "192.168.1.20:8081": false, "localhost.example.com": false, "": false,
	} {
		if got := onThisComputer(&http.Request{Host: host}); got != want {
			t.Errorf("%q: Id button %v, want %v", host, got, want)
		}
	}
	t.Setenv("RENDER", "true") // the hosted site, whatever Host its proxy passes on
	if onThisComputer(&http.Request{Host: "localhost:8081"}) {
		t.Error("the site on Render shows the Id button")
	}
}

// A local copy reads the hosted site's export back whole: the same story ids,
// text, pages and the page plans they are set on.
func TestEditionExportReadsBack(t *testing.T) {
	a := story("news", "politics", 1, true)
	now := time.Now().UTC().Truncate(time.Second)
	a.RewrittenAt = &now
	pages := []EditionPage{
		{No: 1, Name: "Front", Layout: "2026-11-26/0/1", Stories: []string{a.ID.String()}},
		{No: 2, Name: "BizFront", Group: "Business", Layout: "2026-11-26/1/1"},
		{No: 3, Name: "News", Layout: "2026-11-19/0/2"},
	}
	if got := planDays(pages); len(got) != 2 || got[0] != "2026-11-19" || got[1] != "2026-11-26" {
		t.Errorf("plan days %v", got)
	}
	raw, _ := json.Marshal(pages)
	plan := PrintPlan{Date: "2026-11-26", Plan: `{"date":"2026-11-26","wd":4,"eds":[]}`}
	out, err := json.Marshal(edExport{Date: "2026-11-26", Layout: editionLayout, Pages: raw, Articles: []Article{a},
		Plans: []PrintPlan{plan}, Dates: []string{"2026-11-26"}})
	if err != nil {
		t.Fatal(err)
	}
	var back edExport
	if err := json.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	var got []EditionPage
	json.Unmarshal(back.Pages, &got)
	b := back.Articles[0]
	if b.ID != a.ID || b.Content != a.Content || b.SourceURL != a.SourceURL || b.RewrittenAt == nil || !b.RewrittenAt.Equal(now) ||
		len(got) != 3 || got[0].Layout != pages[0].Layout || got[0].Stories[0] != a.ID.String() || back.Layout != editionLayout ||
		len(back.Plans) != 1 || back.Plans[0].Date != plan.Date || back.Plans[0].Plan != plan.Plan {
		t.Errorf("read back %+v / %+v / %+v", b, got, back.Plans)
	}
}

// A supplement's own news runs out before the day's does: its pages take the
// day's other news, and every page gets the text its boxes hold while there
// is news left.
func TestShortPagesShareTheDaysNews(t *testing.T) {
	long := "<p>" + strings.Repeat("A sentence of the story. ", 120) + "</p>" // 3,000 characters
	var all []Article
	for i := 0; i < 400; i++ {
		a := story("news", "politics", i, true)
		a.Content = long
		all = append(all, a)
	}
	for i := 0; i < 3; i++ {
		a := story("business", "economy", 1000+i, true)
		a.Content = long
		all = append(all, a)
	}
	byID := map[string]Article{}
	for _, a := range all {
		byID[a.ID.String()] = a
	}
	general := 0
	for _, p := range layoutEdition(all, tuesday) {
		lp, ok := printPageByKey(p.Layout)
		if !ok {
			t.Fatalf("%s: no plan", p.Layout)
		}
		have := 0
		for _, id := range p.Stories {
			have += textLen(byID[id])
			if p.Group == "Business" && byID[id].Section != "business" {
				general++
			}
		}
		if need := lp.textNeed() * 9 / 10; have < need && len(p.Stories) < lp.capacity()+maxSpares {
			t.Errorf("%s %s: %d of the %d characters its boxes hold", p.Group, p.Name, have, need)
		}
	}
	if general == 0 {
		t.Error("the Business pages took none of the day's other news")
	}
}

// The band at the top of the Star's Sport page (its nameplate, with a small
// picture) is no place for a story: the page draws its own nameplate there.
func TestNameplateBandTakesNoStory(t *testing.T) {
	p := printPage{No: 11, Title: "SPORT", W: 1008, H: 1548, Top: 150, Boxes: []printBox{
		{X: 35, Y: 37, W: 937, H: 155, Kind: "photo", Pics: [][4]int{{693, 58, 86, 87}}},
		{X: 36, Y: 214, W: 688, H: 772, Kind: "story"},
	}}
	if n := p.capacity(); n != 1 {
		t.Errorf("capacity %d, want 1", n)
	}
	all := sampleStories()
	boxes, _ := fillBoxes(p, all[:3])
	if boxes[0].Has || !boxes[1].Has {
		t.Errorf("nameplate band has a story: %v, story box: %v", boxes[0].Has, boxes[1].Has)
	}
}

// A quote box the paper set inside another (both in one story) does not
// repeat the story's quote.
func TestAStoryIsQuotedOnce(t *testing.T) {
	a := story("sports", "cricket", 1, true)
	a.Content = "<p>One.</p><p>Two.</p><p>Three.</p><p>“We know that conditions are tough, and our batters could not adapt to them,” he said.</p><p>Five.</p>"
	p := printPage{No: 11, Title: "SPORT", W: 1008, H: 1548, Top: 150, Boxes: []printBox{
		{X: 36, Y: 214, W: 688, H: 772, Kind: "story"},
		{X: 210, Y: 609, W: 339, H: 370, Kind: "quote"},
		{X: 230, Y: 826, W: 300, H: 134, Kind: "quote"},
	}}
	boxes, _ := fillBoxes(p, []Article{a})
	if boxes[1].Quote == "" {
		t.Fatal("the story's quote box has no quote")
	}
	if boxes[2].Has {
		t.Errorf("the inner quote box repeats the quote %q", boxes[2].Quote)
	}
}

func TestStrayBackslashesGo(t *testing.T) {
	a := Article{Title: `Minister says \"no pressure\"`, Summary: "Plain.", Content: `<p>duties. \&#34;She keeps saying she will return.\&#34; It\&#39;s</p>`}
	a.AfterFind(nil)
	if a.Title != `Minister says "no pressure"` || a.Content != `<p>duties. &#34;She keeps saying she will return.&#34; It&#39;s</p>` || a.Summary != "Plain." {
		t.Errorf("got %q / %q / %q", a.Title, a.Summary, a.Content)
	}
}

func TestNarrowSpacesWiden(t *testing.T) {
	if got := narrowNBSP.Replace("Prime Minister Sheikh Hasina returns on 16 December"); got != "Prime Minister Sheikh Hasina returns on 16 December" {
		t.Errorf("got %q", got)
	}
}
