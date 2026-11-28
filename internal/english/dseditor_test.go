package english

import (
	"context"
	"strings"
	"testing"
	"time"

	"bangla-news-aggregator/internal/ai"
)

// fakeAI answers the AI editor's questions with what the test gives it,
// and keeps the questions.
type fakeAI struct {
	answer func(req ai.GatewayRequest) string
	asked  []ai.GatewayRequest
}

func (f *fakeAI) Run(_ context.Context, req ai.GatewayRequest) (ai.Result, []ai.Result) {
	f.asked = append(f.asked, req)
	r := ai.Result{Provider: "fake", Model: "editor-1", Text: f.answer(req)}
	return r, []ai.Result{r}
}

func TestAIJSON(t *testing.T) {
	var v struct {
		Front []int `json:"front"`
	}
	if err := aiJSON("Here it is:\n```json\n{\"front\": [3, 1]}\n```", &v); err != nil || len(v.Front) != 2 || v.Front[0] != 3 {
		t.Errorf("%v %v", v, err)
	}
	if aiJSON("no idea", &v) == nil {
		t.Error("an answer with no JSON is an error")
	}
}

// The editor puts a guessed desk right; a desk the rules are sure of it
// leaves alone; an answer that is no desk changes nothing.
func TestEditorDesks(t *testing.T) {
	day := time.Date(2026, 11, 27, 9, 0, 0, 0, dhaka)
	stories := []DSStory{
		dsTestStory(1, deskNational, day, 2000, true), // the mosquito story: the city's
		dsTestStory(2, deskNational, day, 2000, true), // a village's: the districts'
		dsTestStory(3, deskSports, day, 2000, true),   // sure: not asked
		dsTestStory(4, deskNational, day, 2000, true), // answered with no desk
	}
	stories[0].Title, stories[1].Title = "Mosquito menace worsens across the capital", "A village takes birds under its wing"
	for i := range stories {
		stories[i].Path = "news/bangladesh"
	}
	stories[2].DeskSure = true
	f := &fakeAI{answer: func(ai.GatewayRequest) string { return `{"desks": {"1": "city", "2": "District", "3": "sports"}}` }}
	e := &dsEditor{ai: f}
	moved, who, err := e.fixDesks(context.Background(), stories)
	if err != nil || who != "fake/editor-1" {
		t.Fatalf("%v %q", err, who)
	}
	if stories[0].Desk != deskCity || stories[1].Desk != deskDistrict || !stories[0].DeskSure || stories[0].DeskAI != deskCity {
		t.Errorf("desks %q %q", stories[0].Desk, stories[1].Desk)
	}
	if stories[3].Desk != deskNational || stories[3].DeskAI != "" {
		t.Errorf("a story answered with no desk is moved: %q", stories[3].Desk)
	}
	if len(moved) != 2 {
		t.Errorf("moved %v", moved)
	}
	q := f.asked[0].User
	if !strings.Contains(q, "1. [news/") || !strings.Contains(q, "Mosquito menace") || strings.Contains(q, "Story 3 ") {
		t.Errorf("asked:\n%s", q)
	}
}

// The editor's front page comes first, the lead first; the back page takes
// none of the front's; numbers out of range are let go.
func TestEditorFront(t *testing.T) {
	day := time.Date(2026, 11, 27, 9, 0, 0, 0, dhaka)
	var stories []DSStory
	ranks := map[string]DSRank{}
	for i := 1; i <= 6; i++ {
		s := dsTestStory(i, deskNational, day, 1000+i*100, true)
		stories = append(stories, s)
		ranks[s.URL] = DSRank{URL: s.URL, Best: i, Score: float64(10 - i)}
	}
	stories = append(stories, dsTestStory(7, deskOpinion, day, 3000, true)) // no opinion on the front
	f := &fakeAI{answer: func(ai.GatewayRequest) string { return `{"front": [3, 1, 99, 3], "back": [1, 2]}` }}
	e := &dsEditor{ai: f}
	p, _, err := e.chooseFront(context.Background(), stories, ranks, 3, 2)
	if err != nil {
		t.Fatal(err)
	}
	// The candidates go by the home page: story 1 is number 1.
	if len(p.Front) != 2 || p.Front[0] != stories[2].ID.String() || p.Front[1] != stories[0].ID.String() {
		t.Errorf("front %v", p.Front)
	}
	if len(p.Back) != 1 || p.Back[0] != stories[1].ID.String() {
		t.Errorf("back %v", p.Back)
	}
	if strings.Contains(f.asked[0].User, "Story 7 ") || !strings.Contains(f.asked[0].User, "home page place 1") {
		t.Errorf("asked:\n%s", f.asked[0].User)
	}
	// Sport: one story at most on the front page, none on the back.
	var sport []DSStory
	for i := 8; i <= 10; i++ {
		s := dsTestStory(i, deskSports, day, 1500, true)
		sport = append(sport, s)
		ranks[s.URL] = DSRank{URL: s.URL, Best: 1, Score: 20 - float64(i)}
	}
	f2 := &fakeAI{answer: func(ai.GatewayRequest) string { return `{"front": [1, 2, 4], "back": [3, 5]}` }}
	sp, _, err := (&dsEditor{ai: f2}).chooseFront(context.Background(), append(append([]DSStory{}, sport...), stories...), ranks, 3, 2)
	if err != nil || len(sp.Front) != 2 || sp.Front[0] != sport[0].ID.String() || sp.Front[1] != stories[0].ID.String() {
		t.Errorf("sport on the front: %v %v", sp.Front, err)
	}
	if len(sp.Back) != 1 || sp.Back[0] != stories[1].ID.String() {
		t.Errorf("sport on the back: %v", sp.Back)
	}
	// Laid out with the editor's choice, its lead leads the front page.
	pages := layoutDSEdition(stories, nil, ranks, time.Date(2026, 11, 28, 0, 0, 0, 0, dhaka), p)
	if pages[0].Name != "FRONT" || len(pages[0].Stories) < 2 || pages[0].Stories[0] != p.Front[0] || pages[0].Stories[1] != p.Front[1] {
		t.Errorf("front page %v", pages[0].Stories)
	}
}

// The editor's notes name the page and the story's headline.
func TestEditorReview(t *testing.T) {
	pages := []EditionPage{
		{No: 1, Name: "FRONT", Stories: []string{"a", "b"}},
		{No: 2, Name: "NEWS", Cont: true},
		{No: 3, Name: "CITY", Stories: []string{"c"}},
	}
	titles := map[string]string{"a": "Fire in Mirpur", "b": "Budget passed", "c": "Fire in Mirpur kills two"}
	f := &fakeAI{answer: func(ai.GatewayRequest) string {
		return `{"issues": [{"page": 3, "story": 3, "kind": "Duplicate", "note": "Same fire as on page 1"}]}`
	}}
	e := &dsEditor{ai: f}
	issues, _, err := e.review(context.Background(), pages, titles, map[string]bool{"b": true})
	if err != nil || len(issues) != 1 || issues[0].Story != "Fire in Mirpur kills two" || issues[0].Kind != "duplicate" || issues[0].Page != 3 {
		t.Errorf("%+v %v", issues, err)
	}
	q := f.asked[0].User
	if !strings.Contains(q, "Page 1 FRONT:") || !strings.Contains(q, "2. Budget passed (older)") || strings.Contains(q, "Page 2") {
		t.Errorf("asked:\n%s", q)
	}
}
