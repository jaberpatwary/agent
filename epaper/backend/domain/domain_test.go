package domain

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	endomain "bangla-news-aggregator/english/backend/domain"
)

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
	got := DropRepeats([]endomain.Article{a, b, c, d, e, f})
	var titles []string
	for _, s := range got {
		titles = append(titles, s.Title)
	}
	if len(got) != 4 || got[0].ID != b.ID || got[1].ID != c.ID {
		t.Fatalf("kept %q", titles)
	}
}

func story(section, sub string, i int, rewritten bool) endomain.Article {
	a := endomain.Article{ID: uuid.New(), Title: fmt.Sprintf("%s %s story %d", section, sub, i), Summary: "A summary.",
		ImageURL: "/img/x.jpg", SourceName: "Dhaka Tribune", SourceURL: fmt.Sprintf("https://example.com/%s/%d", sub, i),
		Section: section, Sub: sub, Rewritten: rewritten, PublishedAt: time.Now().Add(-time.Duration(i) * time.Minute), CreatedAt: time.Now()}
	if rewritten {
		a.Content = "<p>First paragraph.</p><p>Second paragraph.</p>"
	}
	return a
}

func sampleStories() []endomain.Article {
	var out []endomain.Article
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
var tuesday = time.Date(2026, 11, 17, 0, 0, 0, 0, endomain.Dhaka)

func TestEditionPutsEachStoryOnOnePage(t *testing.T) {
	pages := LayoutEdition(sampleStories(), tuesday)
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

func TestThinPagesAreLeftOut(t *testing.T) {
	var all []endomain.Article
	for i := 0; i < 12; i++ {
		all = append(all, story("news", "politics", i, true))
	}
	all = append(all, story("sports", "cricket", 20, true), story("sports", "football", 21, true))
	pages := LayoutEdition(all, tuesday)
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
	if got := HijriDate(tuesday); got != "JAMADIUS SANI 6, 1448 HIJRI" {
		t.Errorf("hijri = %q", got)
	}
	if got := VolNo(tuesday); got != "VOL. XXXVI NO. 293" {
		t.Errorf("vol = %q", got)
	}
	if got := PaperDate(tuesday); got != "TUESDAY NOVEMBER 17, 2026" {
		t.Errorf("date = %q", got)
	}
	if got := JumpHead("MPs may get up to Tk 15cr to soothe constituents"); got != "MPs may get" {
		t.Errorf("jump head = %q", got)
	}
}

// A story box of the Star's e-paper read for its plan: heads, kicker, byline
// mark, a story's rest ("FROM PAGE 1") and where it goes on.
func TestStoryDetail(t *testing.T) {
	var s EPStory
	s.Linked, s.Kicker = 42, " CITY "
	s.Content = append(s.Content, struct {
		Headlines []string `json:"Headlines"`
		Body      string   `json:"Body"`
	}{[]string{"NEW PAY SCALE ", "", "Minimum wage set"}, "<p>▌<b>STAFF</b></p><p>The rest, FROM PAGE 1 &amp; more.</p>"})
	d := StoryDetail(s)
	if len(d.Heads) != 2 || d.Kicker != "CITY" || !d.Byline || !d.From || d.See || d.Linked != 42 || d.Chars < 20 {
		t.Errorf("detail %+v", d)
	}
}

// A paper whose pages are still going up is not taken for the day's plans.
func TestHalfUploadedPaperIsNotTaken(t *testing.T) {
	page := func(title string) MapPage {
		return MapPage{Title: title, W: 1008, H: 1548, Rects: []Rect{{ID: 1, T: 2, X1: 35, Y1: 110, X2: 400, Y2: 600}}}
	}
	m := MapDay{Date: "26/11/2026", Eds: []MapEd{{Name: "Dhaka Edition"}}}
	for _, t := range []string{"FRONT", "NEWS", "CITY", "NEWS", "INTERNATIONAL"} {
		m.Eds[0].Pages = append(m.Eds[0].Pages, page(t))
	}
	if Complete(m) {
		t.Error("five pages taken for a whole paper")
	}
	for _, t := range []string{"EDITORIAL", "OPINION", "ART&ENT", "NEWS", "SPORT", "BACK"} {
		m.Eds[0].Pages = append(m.Eds[0].Pages, page(t))
	}
	if !Complete(m) {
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
		if got := BanglaDate(d); got != want {
			t.Errorf("%s => %q, want %q", in, got, want)
		}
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
	if got := PlanDays(pages); len(got) != 2 || got[0] != "2026-11-19" || got[1] != "2026-11-26" {
		t.Errorf("plan days %v", got)
	}
	raw, _ := json.Marshal(pages)
	plan := PrintPlan{Date: "2026-11-26", Plan: `{"date":"2026-11-26","wd":4,"eds":[]}`}
	out, err := json.Marshal(EdExport{Date: "2026-11-26", Layout: EditionLayout, Pages: raw, Articles: []endomain.Article{a},
		Plans: []PrintPlan{plan}, Dates: []string{"2026-11-26"}})
	if err != nil {
		t.Fatal(err)
	}
	var back EdExport
	if err := json.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	var got []EditionPage
	json.Unmarshal(back.Pages, &got)
	b := back.Articles[0]
	if b.ID != a.ID || b.Content != a.Content || b.SourceURL != a.SourceURL || b.RewrittenAt == nil || !b.RewrittenAt.Equal(now) ||
		len(got) != 3 || got[0].Layout != pages[0].Layout || got[0].Stories[0] != a.ID.String() || back.Layout != EditionLayout ||
		len(back.Plans) != 1 || back.Plans[0].Date != plan.Date || back.Plans[0].Plan != plan.Plan {
		t.Errorf("read back %+v / %+v / %+v", b, got, back.Plans)
	}
}

// A supplement's own news runs out before the day's does: its pages take the
// day's other news, and every page gets the text its boxes hold while there
// is news left.
func TestShortPagesShareTheDaysNews(t *testing.T) {
	long := "<p>" + strings.Repeat("A sentence of the story. ", 120) + "</p>" // 3,000 characters
	var all []endomain.Article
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
	byID := map[string]endomain.Article{}
	for _, a := range all {
		byID[a.ID.String()] = a
	}
	general := 0
	for _, p := range LayoutEdition(all, tuesday) {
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
	boxes, _ := fillBoxes(p, []endomain.Article{a})
	if boxes[1].Quote == "" {
		t.Fatal("the story's quote box has no quote")
	}
	if boxes[2].Has {
		t.Errorf("the inner quote box repeats the quote %q", boxes[2].Quote)
	}
}

// Each story goes to the desk whose pages print it, as The Daily Star's
// printed paper does (cases from the site's stories of 26–28 Nov 2026).
func TestDeskOf(t *testing.T) {
	cases := []struct {
		path, byline, title, lede string
		desk                      string
	}{
		{"opinion/editorial", "", "Act now to curb antibiotic resistance", "", DeskEditorial},
		{"opinion/views", "Altaf Parvez", "Bangladesh’s problems are rooted in systemic inequalities", "", DeskOpinion},
		{"sports/cricket", "AFP, Sydney", "Lyon dropped from Australia Test squad", "", DeskSports},
		{"business/organisation-news", "Star Business Desk", "KFC Bangladesh opens 50th restaurant in Dhaka", "", DeskBusiness},
		{"culture/books-literature", "Nazia Manzoor", "The unspoken and misheard", "", DeskBooks},
		{"culture/books", "Subhoranjan Dasgupta", "Mahasweta Devi on literature", "", DeskBooks},
		{"culture/entertainment", "Arts & Entertainment Desk", "Australian WWE star Bronson Reed dies at 38", "", DeskArts},
		{"life-living/travel", "Zawad Arif Arian", "Planning an international holiday?", "", DeskLifestyle},
		{"rising-stars/news", "Shoumik Zubyer", "Metacognition and systems thinking", "", DeskYouth},
		{"campus/news", "", "NSU School of Business and Economics earns accreditation", "", DeskYouth},
		{"youth/careers", "Mokammel Shuvo", "The sea shaped Nasima’s childhood", "", DeskYouth},
		{"weekend-read/news", "Pinaki Roy", "Against the tide, for the children of Tindu", "", DeskWeekend},
		{"slow-reads/big-picture", "Karar Zunaid Ahsan", "The dangers of a fragmented health system", "", DeskSlowReads},
		{"ds/my-endomain.Dhaka", "Jawwad Sami Neogi", "The making of an archive", "", DeskDS},
		{"ds/law-our-rights", "", "Rights of the accused", "", DeskLaw},
		{"health/news", "", "Beyond TB: the hidden danger of a lingering cough", "", DeskHealth},
		{"news/technology", "Tech & Startup Desk", "WhatsApp users can now schedule messages", "", DeskTech},
		{"star-multimedia/news", "", "How much further could gold prices drop?", "", DeskVideo},
		{"chattogram/news", "Staff Correspondent, Ctg", "20 brokers fined Tk 2.59 lakh at CMCH", "", DeskDistrict},
		{"news/world", "Reuters", "Canada's top court upholds Quebec law", "", DeskWorld},
		{"news/news", "AFP, Paris", "Marquez to end storied career", "", DeskWorld},
		{"news/crime-justice", "Our Correspondent, Lalmonirhat", "Two held over auto-rickshaw driver’s death", "", DeskDistrict},
		{"news/politics", "Staff Correspondent, Ctg", "‘We won’t accept any foreign hegemony’", "", DeskDistrict},
		{"news/news", "BSS, Rajshahi", "Mango growers count losses", "", DeskDistrict},
		{"news/news", "BSS, Dhaka", "PM joins National University principals' conference", "", DeskNational},
		{"news/crime-justice", "Staff Correspondent", "Hotel manager hacked to death in Wari", "", DeskCity},
		{"news/bangladesh", "Shaheen Mollah", "Last week’s rain nearly doubles veggie prices", "Prices of most vegetables have nearly doubled in the capital’s kitchen markets", DeskCity},
		{"news/politics", "Staff Correspondent", "Month of victory: BNP, Jamaat, NCP line up rallies to resist sabotage", "", DeskNational},
		{"news/news", "FM Mizanur Rahaman", "Chattogram traffic police put on night duty amid sabotage fears", "", DeskDistrict},
		{"news/bangladesh", "Mahmudul Hasan", "Meta plans own setup in Bangladesh", "", DeskNational},
	}
	for _, c := range cases {
		if got, _ := DeskOf(c.path, c.byline, c.title, c.lede); got != c.desk {
			t.Errorf("%s / %q / %q: desk %q, want %q", c.path, c.byline, c.title, got, c.desk)
		}
	}
}

// dsTestStory is a story of the site's, of about chars characters of text in
// paragraphs of 300.
func dsTestStory(n int, desk string, at time.Time, chars int, photo bool) DSStory {
	var body strings.Builder
	for left := chars; left > 0; left -= 300 {
		w := min(left, 300) / 6
		body.WriteString("<p>" + strings.TrimSpace(strings.Repeat("words ", max(1, w))) + ".</p>")
	}
	s := DSStory{ID: uuid.New(), URL: fmt.Sprintf("https://www.thedailystar.net/news/%s/story-%d", desk, n), Desk: desk,
		Title: fmt.Sprintf("Story %d of the %s desk", n, desk), Body: body.String(), PublishedAt: at}
	s.Chars = len(TagStrip.ReplaceAllString(s.Body, ""))
	if photo {
		s.Photo = fmt.Sprintf("https://tds-images.thedailystar.net/%d.jpg", n)
		s.PhotoCaption = "A caption. Photo: Star"
	}
	return s
}

// A photo's credit is the last "Photo: …" of its caption, when short.
func TestCreditOf(t *testing.T) {
	for _, c := range []struct{ in, caption, credit string }{
		{"Police at the scene. Photo: Star", "Police at the scene.", "Photo: Star"},
		{"File photo: An Iranian drone on show in Tehran, July 26, 2026. Photo: Reuters", "File photo: An Iranian drone on show in Tehran, July 26, 2026.", "Photo: Reuters"},
		{"Photo: Collected", "", "Photo: Collected"},
		{"File photo", "", "File photo"},
		{"Visual: Star", "", "Visual: Star"},
		{"AI generated image", "AI generated image", ""},
	} {
		if caption, credit := creditOf(c.in); caption != c.caption || credit != c.credit {
			t.Errorf("%q: %q, %q", c.in, caption, credit)
		}
	}
}

// The edition prints every story of the day once, whole, on its desk's
// pages; every desk has its page, a desk with nothing new its older stories
// (dated); the text no box holds goes on in continuation pages.
func TestLayoutDSEdition(t *testing.T) {
	day := time.Date(2026, 11, 28, 0, 0, 0, 0, endomain.Dhaka)
	yesterday := day.AddDate(0, 0, -1).Add(9 * time.Hour)
	counts := map[string]int{DeskNational: 18, DeskCity: 4, DeskDistrict: 20, DeskSports: 27, DeskArts: 7, DeskOpinion: 3,
		DeskEditorial: 2, DeskSlowReads: 3, DeskTech: 1, DeskYouth: 1, DeskBusiness: 6, DeskPhoto: 1}
	var stories, older []DSStory
	ranks := map[string]DSRank{}
	n := 0
	for _, desk := range []string{DeskNational, DeskCity, DeskDistrict, DeskSports, DeskArts, DeskOpinion, DeskEditorial,
		DeskSlowReads, DeskTech, DeskYouth, DeskBusiness, DeskPhoto} {
		for i := 0; i < counts[desk]; i++ {
			n++
			s := dsTestStory(n, desk, yesterday.Add(time.Duration(n)*time.Minute), 1200+(n*937)%7000, n%3 != 0)
			stories = append(stories, s)
			if n%4 == 0 {
				ranks[s.URL] = DSRank{URL: s.URL, Score: float64(n%7) / 7}
			}
		}
	}
	// The world desk and Lifestyle have nothing new, but older stories; Law,
	// Health, Books, Star Features and Weekend Read have none at all.
	for _, desk := range []string{DeskWorld, DeskWorld, DeskWorld, DeskLifestyle, DeskNational, DeskNational, DeskNational, DeskDistrict} {
		n++
		older = append(older, dsTestStory(n, desk, day.AddDate(0, 0, -3).Add(time.Duration(n)*time.Minute), 2500, true))
	}
	pages := LayoutDSEdition(stories, older, ranks, day, DSPicks{})

	day1 := map[string]bool{}
	for _, s := range stories {
		day1[s.ID.String()] = true
	}
	placed := map[string]int{}
	desks := map[string]bool{}
	conts := map[string]int{}
	for i, p := range pages {
		if p.No != i+1 {
			t.Fatalf("page %d is numbered %d", i+1, p.No)
		}
		desks[p.Desk] = true
		if p.Cont {
			conts[p.Group]++
			if !strings.HasPrefix(p.Layout, dsContKey) || len(p.Stories) > 0 {
				t.Errorf("continuation page %d: layout %q, %d stories", p.No, p.Layout, len(p.Stories))
			}
		}
		for _, id := range p.Fillers {
			if day1[id] {
				t.Errorf("a story of the day is a filler on page %d", p.No)
			}
			placed[id]++
		}
		if p.Layout == DSPhotosKey { // the photographs of stories printed elsewhere
			continue
		}
		for _, id := range p.Stories {
			placed[id]++
		}
	}
	for _, s := range stories {
		if placed[s.ID.String()] != 1 {
			t.Errorf("%s (%s) is on %d pages", s.Title, s.Desk, placed[s.ID.String()])
		}
	}
	for _, s := range older {
		if placed[s.ID.String()] > 1 {
			t.Errorf("older %s is printed %d times", s.Title, placed[s.ID.String()])
		}
	}
	for _, d := range []string{DeskNational, DeskCity, DeskDistrict, DeskWorld, DeskEditorial, DeskOpinion, DeskArts, DeskSports,
		DeskBusiness, DeskHealth, DeskSlowReads, DeskLaw, DeskBooks, DeskDS, DeskYouth, DeskLifestyle, DeskWeekend, DeskPhoto, DeskTech} {
		if !desks[d] {
			t.Errorf("no page of the %s desk", d)
		}
	}
	if conts[""] == 0 {
		t.Errorf("the Dhaka Edition has no continuation page")
	}
	if pages[0].Name != "FRONT" || len(pages[0].Stories) == 0 {
		t.Fatalf("the first page is %q with %d stories", pages[0].Name, len(pages[0].Stories))
	}
	for _, p := range pages {
		if p.Desk == DeskWorld && (!p.Older || len(p.Stories) == 0) {
			t.Errorf("the world page should print the older world stories: older=%v, %d stories", p.Older, len(p.Stories))
		}
	}

	// Drawn as the e-paper draws it, every story of the day is set once in
	// a box with its text (a story box, the IN BRIEF column or among a page's
	// spares): a news photo box never takes a story's text away.
	byID := map[string]endomain.Article{}
	for _, s := range append(append([]DSStory{}, stories...), older...) {
		byID[s.ID.String()] = s.Article(day)
	}
	drawn, _, _ := DrawPagesWith(day.Format("2006-01-02"), pages, byID, DSPlanByKey, true)
	text := map[string]int{}
	for _, d := range drawn {
		if d.Key == DSPhotosKey {
			continue
		}
		for _, b := range d.Boxes {
			switch {
			case !b.Has:
			case b.Kind == "story":
				text[b.Story.ID.String()]++
			case b.Kind == "brief":
				for _, a := range b.Briefs {
					text[a.ID.String()]++
				}
			case b.Kind == "jump":
				t.Errorf("page %d: a box kept for another page's story", d.No)
			}
			if b.Has && b.Kind == "story" && !d.Cont && b.JumpKey == "" && conts[d.Group] > 0 {
				t.Errorf("page %d: a story box that cannot go on", d.No)
			}
		}
		for _, a := range d.Spares {
			text[a.ID.String()]++
		}
	}
	for _, s := range stories {
		if text[s.ID.String()] != 1 {
			t.Errorf("%s (%s) is set %d times", s.Title, s.Desk, text[s.ID.String()])
		}
	}
}

// A story is saved with the page it begins on, as the page list names it:
// the Dhaka Edition's pages by their number, a supplement's by its own.
func TestStoryPage(t *testing.T) {
	pages := []EditionPage{
		{No: 1, Name: "Front Page", Stories: []string{"a", "b"}},
		{No: 2, Name: "City", Stories: []string{"c"}, Fillers: []string{"old"}},
		{No: 3, Name: "BizFront", Group: "Business", Stories: []string{"d"}},
		{No: 4, Name: "Markets", Group: "Business", Stories: []string{"e"}},
	}
	for id, want := range map[string]struct {
		no    int
		label string
	}{"b": {1, "1: FRONT"}, "c": {2, "2: CITY"}, "old": {2, "2: CITY"}, "d": {3, "Business 1: BIZFRONT"}, "e": {4, "Business 2: MARKETS"}} {
		no, label, ok := StoryPage(pages, id)
		if !ok || no != want.no || label != want.label {
			t.Errorf("%s: page %d %q %v, want %d %q", id, no, label, ok, want.no, want.label)
		}
	}
	if _, _, ok := StoryPage(pages, "none"); ok {
		t.Error("a story not in the edition has a page")
	}
}

func TestEmailAndPassword(t *testing.T) {
	for e, ok := range map[string]bool{"reader@example.com": true, "a.b+c@mail.example.bd": true, "no-at.example.com": false,
		"two@@example.com": false, "space @example.com": false, "x@localhost": false, "Name <x@example.com>": false} {
		if ValidEmail(e) != ok {
			t.Errorf("ValidEmail(%q) = %v", e, !ok)
		}
	}
	if NormEmail("  Reader@Example.COM ") != "reader@example.com" {
		t.Error("an email is kept in small letters, without spaces")
	}
	for _, c := range []struct{ p, again, want string }{
		{"short", "short", "short"}, {"long enough", "long enough", ""}, {"long enough", "long enougH", "mismatch"},
		{strings.Repeat("x", 73), strings.Repeat("x", 73), "long"},
	} {
		if got := PasswordProblem(c.p, c.again); got != c.want {
			t.Errorf("PasswordProblem(%q) = %q, want %q", c.p, got, c.want)
		}
	}
	for _, p := range []string{"01711623910", "+880 1711-623910"} {
		if !PhoneRe.MatchString(p) {
			t.Errorf("%q is a mobile number", p)
		}
	}
	if PhoneRe.MatchString("call me") {
		t.Error("words are no mobile number")
	}
}

func TestPlans(t *testing.T) {
	if p, ok := PlanByID(5); !ok || p.Taka != 350 || p.Days != 90 {
		t.Errorf("plan 5: %+v", p)
	}
	if _, ok := PlanByID(2); ok {
		t.Error("there is no plan 2")
	}
	if PlanOf("13") == nil || PlanOf("x") != nil || PlanOf("") != nil {
		t.Error("planOf")
	}
}
