package english

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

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
	s.Chars = len(tagStrip.ReplaceAllString(s.Body, ""))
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
	day := time.Date(2026, 11, 28, 0, 0, 0, 0, dhaka)
	yesterday := day.AddDate(0, 0, -1).Add(9 * time.Hour)
	counts := map[string]int{deskNational: 18, deskCity: 4, deskDistrict: 20, deskSports: 27, deskArts: 7, deskOpinion: 3,
		deskEditorial: 2, deskSlowReads: 3, deskTech: 1, deskYouth: 1, deskBusiness: 6, deskPhoto: 1}
	var stories, older []DSStory
	ranks := map[string]DSRank{}
	n := 0
	for _, desk := range []string{deskNational, deskCity, deskDistrict, deskSports, deskArts, deskOpinion, deskEditorial,
		deskSlowReads, deskTech, deskYouth, deskBusiness, deskPhoto} {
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
	for _, desk := range []string{deskWorld, deskWorld, deskWorld, deskLifestyle, deskNational, deskNational, deskNational, deskDistrict} {
		n++
		older = append(older, dsTestStory(n, desk, day.AddDate(0, 0, -3).Add(time.Duration(n)*time.Minute), 2500, true))
	}
	pages := layoutDSEdition(stories, older, ranks, day, dsPicks{})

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
		if p.Layout == dsPhotosKey { // the photographs of stories printed elsewhere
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
	for _, d := range []string{deskNational, deskCity, deskDistrict, deskWorld, deskEditorial, deskOpinion, deskArts, deskSports,
		deskBusiness, deskHealth, deskSlowReads, deskLaw, deskBooks, deskDS, deskYouth, deskLifestyle, deskWeekend, deskPhoto, deskTech} {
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
		if p.Desk == deskWorld && (!p.Older || len(p.Stories) == 0) {
			t.Errorf("the world page should print the older world stories: older=%v, %d stories", p.Older, len(p.Stories))
		}
	}

	// Drawn as the e-paper draws it, every story of the day is set once in
	// a box with its text (a story box, the IN BRIEF column or among a page's
	// spares): a news photo box never takes a story's text away.
	byID := map[string]Article{}
	for _, s := range append(append([]DSStory{}, stories...), older...) {
		byID[s.ID.String()] = s.article(day)
	}
	drawn, _, _ := drawPagesWith(day.Format("2006-01-02"), pages, byID, dsPlanByKey, true)
	text := map[string]int{}
	for _, d := range drawn {
		if d.Key == dsPhotosKey {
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
