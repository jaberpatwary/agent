package gateway

import "testing"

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
