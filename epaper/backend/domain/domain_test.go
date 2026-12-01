package domain

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	endomain "bangla-news-aggregator/english/backend/domain"
)

// The hosted site's (Render, main) tests of the e-paper's rules.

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
		"2027-03-15": "Chaitra 1, 1433 BS", // Chaitra always starts on 15 March
	}
	for in, want := range cases {
		d, _ := time.Parse("2006-01-02", in)
		if got := banglaDate(d); got != want {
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
