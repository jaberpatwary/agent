package english

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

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
		no, label, ok := storyPage(pages, id)
		if !ok || no != want.no || label != want.label {
			t.Errorf("%s: page %d %q %v, want %d %q", id, no, label, ok, want.no, want.label)
		}
	}
	if _, _, ok := storyPage(pages, "none"); ok {
		t.Error("a story not in the edition has a page")
	}
}

func TestInitialAndCut(t *testing.T) {
	for in, want := range map[string]string{"jaber": "J", "  md. Rahim": "M", "@x": "X", "": "?", "ঢাকা": "ঢ"} {
		if got := initial(in); got != want {
			t.Errorf("initial(%q) = %q, want %q", in, got, want)
		}
	}
	if got := cutRunes("ঢাকা  শহর", 4); got != "ঢাক…" {
		t.Errorf("cutRunes = %q", got)
	}
	if got := cutRunes("short", 10); got != "short" {
		t.Errorf("cutRunes = %q", got)
	}
}

// The reader's panel in the e-paper, and their own pages, draw with what
// they show.
func TestReaderPagesDraw(t *testing.T) {
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, dhaka)
	r := &Reader{ID: uuid.New(), Email: "reader@example.com", Name: "A Reader", Phone: "01711000000", Password: "x", CreatedAt: now.AddDate(0, -2, 0)}
	base := func(extra map[string]any) map[string]any {
		d := map[string]any{"Token": strings.Repeat("a", 64), "Today": now, "Plans": readerPlans, "Paywall": true, "Reader": r}
		for k, v := range extra {
			d[k] = v
		}
		return d
	}
	fav := favItem{Favourite: Favourite{StoryID: uuid.NewString(), Date: "2026-11-28", Page: 3, PageName: "3: CITY", Title: "Mosquito menace"},
		URL: "/epaper/DhakaEdition?eid=1&edate=28%2F11%2F2026&pgid=3&view=2&aid=x", Thumb: "/epaper/img?w=300&u=x", Day: "28 November 2026"}
	for _, c := range []struct {
		name string
		data map[string]any
		want []string
	}{
		{"en_ep_profile.html", base(map[string]any{"Form": map[string]string{"Name": "A Reader", "Phone": "01711000000"}, "Sub": &Subscription{},
			"Until": now.AddDate(0, 3, 0), "Ways": []string{"Email and password", "Google"}, "FavCount": int64(2), "Since": now.AddDate(0, -2, 0),
			"Subs": []subRow{{Plan: "3 Months Access", Amount: 350, From: now, To: now.AddDate(0, 3, 0), Now: true}}}),
			[]string{"My profile", `aria-current="page">My Profile`, ">A<", "reader@example.com", "29 September 2026", "Email and password, Google",
				"01711000000", "3 Months Access", "350 ৳", `class="acc-now"`, "runs until <b>1 March 2027</b>", "<td>1 Mar 2027</td>",
				"Extend my subscription", `action="/epaper/profile"`,
				`name="_token"`, `readonly`}},
		{"en_ep_profile.html", base(map[string]any{"Form": map[string]string{}, "Since": now, "Err": accountErrors["name"]}),
			[]string{"You have no subscription running", "Choose a plan", "Please give your name", ">—<"}},
		{"en_ep_password.html", base(map[string]any{"HasPassword": true, "Err": accountErrors["bad-current"]}),
			[]string{"Change password", `name="current"`, "current-password", "new-password", `name="password2"`, "Your present password is not right",
				"Any other browser signed in", "/epaper/forgot", `autocomplete="username"`}},
		{"en_ep_password.html", base(map[string]any{"HasPassword": false}),
			[]string{"signs in with Google or Facebook", `name="password"`}},
		{"en_ep_favourites.html", base(map[string]any{"Favs": []favItem{fav}}),
			[]string{"My favourite articles", "1 saved", "Mosquito menace", "28 November 2026 · Page 3: CITY", "aid=x", "/epaper/img?w=300",
				`action="/epaper/fav/` + fav.StoryID + `"`, `name="on" value="0"`, `name="back" value="1"`, "Remove"}},
		{"en_ep_favourites.html", base(map[string]any{"Favs": []favItem{}}),
			[]string{"No favourite articles yet", "Save as favourite",
				// The footer, as the Star's panel has it.
				`class="acc-foot-menu"`, ">Privacy Policy<", ">About Us<", "© 2026 / thedailystar.net | Powered By: <span class=\"acc-copy-by\">Jaber Patwary</span>",
				"Copyright: Any unauthorized use or reproduction of The Daily Star content"}},
	} {
		var b bytes.Buffer
		if err := tpl(t).ExecuteTemplate(&b, c.name, c.data); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		page := b.String()
		for _, w := range c.want {
			if !strings.Contains(page, w) {
				t.Errorf("%s lacks %q", c.name, w)
			}
		}
		if strings.Contains(page, "<no value>") {
			t.Errorf("%s prints <no value>", c.name)
		}
	}

	// The e-paper with a reader signed in: the name in the tool bar, the
	// panel, the heart in the Text View, and the form token and favourites
	// the viewer sends them with.
	all := sampleStories()
	pages := layoutEdition(all, tuesday)
	byID := map[string]Article{}
	for _, a := range all {
		byID[a.ID.String()] = a
	}
	drawn, groups, main := drawPages("2026-11-17", pages, byID)
	data := map[string]any{"Date": "2026-11-17", "Day": tuesday, "Pages": drawn, "Groups": groups, "Page": 1, "View": 2,
		"Dates": []string{"2026-11-17"}, "BanglaDate": banglaDate(tuesday), "PageCount": main, "Ticker": all[:3],
		"Reader": &Reader{Email: "jaber", Name: "jaber"}, "Token": strings.Repeat("c", 64), "Until": now.AddDate(10, 0, 0),
		"Favs": []string{all[0].ID.String()}}
	out := draw(t, "en_epaper.html", data)
	for _, w := range []string{`class="ep-user" data-user`, `<span class="ep-user-name">jaber</span>`, `data-acc role="dialog"`,
		`<span class="ep-acc-avatar" aria-hidden="true">J</span>`, `id="ep-acc-name">jaber<`, `href="/epaper/password">Change Password`,
		`href="/epaper/profile">MY PROFILE`, `href="/epaper/favourites">MY FAVOURITE ARTICLES`, ">LOGOUT<", "data-fav", "Save as favourite",
		`token: "` + strings.Repeat("c", 64) + `"`, `favs: ["` + all[0].ID.String() + `"]`, "29 November 2036", `href="/epaper/profile">MY ACCOUNT`,
		`data-layout="49"`} {
		if !strings.Contains(out, w) {
			t.Errorf("the e-paper signed in lacks %q", w)
		}
	}
	// Without a reader (no paywall): Sign in, and no panel, heart or token.
	delete(data, "Reader")
	delete(data, "Token")
	out = draw(t, "en_epaper.html", data)
	if !strings.Contains(out, `<span class="ep-user-name">Sign in</span>`) {
		t.Error("the e-paper signed out has no Sign in")
	}
	for _, w := range []string{"data-acc", "data-fav", "token:", "favs:"} {
		if strings.Contains(out, w) {
			t.Errorf("the e-paper signed out has %q", w)
		}
	}
}
