package handler

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	endomain "bangla-news-aggregator/english/backend/domain"
	"bangla-news-aggregator/epaper/backend/domain"
)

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

func tpl(t *testing.T) *template.Template {
	t.Helper()
	return template.Must(template.New("").Funcs(funcs()).ParseGlob("../../frontend/templates/*.html"))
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

func TestEPaperDraws(t *testing.T) {
	all := sampleStories()
	pages := domain.LayoutEdition(all, tuesday)
	byID := map[string]endomain.Article{}
	for _, a := range all {
		byID[a.ID.String()] = a
	}
	drawn, groups, main := domain.DrawPages("2026-11-17", pages, byID)
	data := map[string]any{"Date": "2026-11-17", "Day": tuesday,
		"Pages": drawn, "Groups": groups, "Page": 1, "View": 2, "Dates": []string{"2026-11-17", "2026-11-16"},
		"BanglaDate": domain.BanglaDate(tuesday), "PageCount": main, "Ticker": all[:3]}
	out := draw(t, "en_epaper.html", data)
	for _, want := range []string{"np-front", "Journalism Without Fear or Favour", "DHAKA TUESDAY NOVEMBER 17, 2026", "AGRAHAYAN 2, 1433 BS",
		"data-story=", `<template id="st-`, "Dhaka Edition", `value="2026-11-17"`, "YOUR RIGHT", "REGD. NO. DA 781", "VOL. XXXVI NO. 293",
		"JAMADIUS SANI 6, 1448 HIJRI", "PLUS LIFE STYLE: TK 15.00", "PHOTO: COLLECTED", "SEE PAGE 2 COL", "FROM PAGE 1", "np-k-photo", "np-k-jump",
		`class="np-folio"`, "/epaper/static/emblem.svg", `class="np-bizmast"`, "FOUNDER EDITOR:", "EDITOR &amp; PUBLISHER:", "ARTS &amp; ENTERTAINMENT",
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

// Only the site's own photos are made smaller here; the e-paper's addresses
// for them; a page's hidden text has no photo to fetch.
func TestEPImg(t *testing.T) {
	for u, ok := range map[string]bool{
		"https://www.thedailystar.net/sites/default/files/2026-11/a.jpg":    true,
		"https://images.thedailystar.net/sites/default/files/2026-11/b.jpg": true,
		"https://evil.example/a.jpg":                                        false,
		"file:///etc/passwd":                                                false,
		"https://www.thedailystar.net.evil/":                                false,
	} {
		if domain.EPImgHost(u) != ok {
			t.Errorf("domain.EPImgHost(%q) = %v", u, !ok)
		}
	}
	if got := domain.EPImg("https://www.thedailystar.net/sites/default/files/2026-11/a b.jpg", 1000); got != "/epaper/img?w=1000&u=https%3A%2F%2Fwww.thedailystar.net%2Fsites%2Fdefault%2Ffiles%2F2026-11%2Fa+b.jpg" {
		t.Errorf("epImg %q", got)
	}
	if got := domain.EPImg("https://other.example/x.jpg", 1000); got != "https://other.example/x.jpg" {
		t.Errorf("another site's photo is kept: %q", got)
	}
	body := `<p>One.</p><figure><img src="https://www.thedailystar.net/x.jpg" alt=""><figcaption>Photo: Star</figcaption></figure><p>Two <img src="https://www.thedailystar.net/y.jpg">.</p>`
	if got := textOnly(body); got != `<p>One.</p><p>Two .</p>` {
		t.Errorf("textOnly %q", got)
	}
	small := smallPhotos(body)
	if !strings.Contains(small, `<img src="/epaper/img?w=1000&amp;u=https%3A%2F%2Fwww.thedailystar.net%2Fx.jpg" loading="lazy" alt="">`) || !strings.Contains(small, "<figcaption>Photo: Star</figcaption>") {
		t.Errorf("smallPhotos %q", small)
	}
}

// Signed in, a reader goes on only to a page of the e-paper on this site.
func TestSafeNext(t *testing.T) {
	for in, want := range map[string]string{
		"/epaper/DhakaEdition?eid=1&edate=28/11/2026": "/epaper/DhakaEdition?eid=1&edate=28/11/2026",
		"/epaper/subscribe?plan=5":                    "/epaper/subscribe?plan=5",
		"//evil.example/epaper":                       "",
		"https://evil.example/epaper":                 "",
		"/en/":                                        "",
		"/epaper\\evil":                               "",
		"/epaper\r\nSet-Cookie: x=1":                  "",
		"":                                            "",
	} {
		if got := safeNext(in); got != want {
			t.Errorf("safeNext(%q) = %q, want %q", in, got, want)
		}
	}
}

// Every page of the panel draws, with its form token and fields.
func TestAccountPagesDraw(t *testing.T) {
	now := time.Date(2026, 11, 28, 10, 0, 0, 0, endomain.Dhaka)
	r := &domain.Reader{ID: uuid.New(), Email: "reader@example.com", Name: "A Reader"}
	p, _ := domain.PlanByID(5)
	base := func(extra map[string]any) map[string]any {
		d := map[string]any{"Token": strings.Repeat("a", 64), "Today": now, "Plans": domain.ReaderPlans, "Paywall": true}
		for k, v := range extra {
			d[k] = v
		}
		return d
	}
	for _, c := range []struct {
		name string
		data map[string]any
		want []string
	}{
		{"en_ep_login.html", base(map[string]any{"Err": accountErrors["bad-login"], "Email": "x@example.com"}),
			[]string{"SATURDAY</b>, November 28, 2026", "Dear Readers", "subscribe?plan=13", "800", `name="_token"`, "Remember Me",
				"Show Password", "/epaper/forgot", "/epaper/register", "/epaper/auth/google", "The email or the password is not right", `value="x@example.com"`}},
		{"en_ep_login.html", base(map[string]any{"Reader": r, "Sub": &domain.Subscription{}, "Until": now.AddDate(0, 1, 0)}),
			[]string{"Signed in as", "A Reader", "28 December 2026", "Read today's ePaper", "/epaper/logout"}},
		{"en_ep_register.html", base(map[string]any{"Plan": &p, "Form": map[string]string{"Name": "A <b>Reader</b>"}}),
			[]string{"Create your account", "3 Months Access", `name="plan" value="5"`, "A &lt;b&gt;Reader&lt;/b&gt;", "new-password"}},
		{"en_ep_forgot.html", base(map[string]any{}), []string{"Forgot your password?", "Send the link"}},
		{"en_ep_reset.html", base(map[string]any{"Reset": strings.Repeat("b", 64)}), []string{"Set a new password", strings.Repeat("b", 64)}},
		{"en_ep_subscribe.html", base(map[string]any{"Reader": r, "Plan": &p, "Payment": "test", "From": now, "To": now.AddDate(0, 0, 90)}),
			[]string{"3 Months Access", "350", "26 February 2027", "Test payment", "Pay 350"}},
		{"en_ep_editor.html", base(map[string]any{"Dates": []string{"2026-11-28"},
			"Note":   domain.DSEditorNote{Date: "2026-11-28", Model: "gemini/x", Reviewed: true, UpdatedAt: now},
			"Front":  []struct{ Title, URL, Desk, From string }{{"Lead story", "https://www.thedailystar.net/a", "national", ""}},
			"Moved":  []struct{ Title, URL, Desk, From string }{{"Mosquito menace", "https://www.thedailystar.net/b", "city", "national"}},
			"Issues": []domain.DSIssue{{Page: 4, Story: "Fire twice", Kind: "duplicate", Note: "same fire"}}}),
			[]string{"AI editor's notes", "28 Nov 2026", "gemini/x", "LEAD", "Lead story", "national → city", "page 4", "same fire"}},
		{"en_ep_editor.html", base(map[string]any{}), []string{"No notes yet"}},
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
}

func TestInitialAndCut(t *testing.T) {
	for in, want := range map[string]string{"jaber": "J", "  md. Rahim": "M", "@x": "X", "": "?", "ঢাকা": "ঢ"} {
		if got := initial(in); got != want {
			t.Errorf("initial(%q) = %q, want %q", in, got, want)
		}
	}
	if got := domain.CutRunes("ঢাকা  শহর", 4); got != "ঢাক…" {
		t.Errorf("cutRunes = %q", got)
	}
	if got := domain.CutRunes("short", 10); got != "short" {
		t.Errorf("cutRunes = %q", got)
	}
}

// The reader's panel in the e-paper, and their own pages, draw with what
// they show.
func TestReaderPagesDraw(t *testing.T) {
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, endomain.Dhaka)
	r := &domain.Reader{ID: uuid.New(), Email: "reader@example.com", Name: "A Reader", Phone: "01711000000", Password: "x", CreatedAt: now.AddDate(0, -2, 0)}
	base := func(extra map[string]any) map[string]any {
		d := map[string]any{"Token": strings.Repeat("a", 64), "Today": now, "Plans": domain.ReaderPlans, "Paywall": true, "Reader": r}
		for k, v := range extra {
			d[k] = v
		}
		return d
	}
	fav := favItem{Favourite: domain.Favourite{StoryID: uuid.NewString(), Date: "2026-11-28", Page: 3, PageName: "3: CITY", Title: "Mosquito menace"},
		URL: "/epaper/DhakaEdition?eid=1&edate=28%2F11%2F2026&pgid=3&view=2&aid=x", Thumb: "/epaper/img?w=300&u=x", Day: "28 November 2026"}
	for _, c := range []struct {
		name string
		data map[string]any
		want []string
	}{
		{"en_ep_profile.html", base(map[string]any{"Form": map[string]string{"Name": "A Reader", "Phone": "01711000000"}, "Sub": &domain.Subscription{},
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
	pages := domain.LayoutEdition(all, tuesday)
	byID := map[string]endomain.Article{}
	for _, a := range all {
		byID[a.ID.String()] = a
	}
	drawn, groups, main := domain.DrawPages("2026-11-17", pages, byID)
	data := map[string]any{"Date": "2026-11-17", "Day": tuesday, "Pages": drawn, "Groups": groups, "Page": 1, "View": 2,
		"Dates": []string{"2026-11-17"}, "BanglaDate": domain.BanglaDate(tuesday), "PageCount": main, "Ticker": all[:3],
		"Reader": &domain.Reader{Email: "jaber", Name: "jaber"}, "Token": strings.Repeat("c", 64), "Until": now.AddDate(10, 0, 0),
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

// A page of the e-paper that does not exist draws the e-paper's own 404.
func TestErrorPageDraws(t *testing.T) {
	out := draw(t, "ep_error.html", map[string]any{})
	if !strings.Contains(out, "could not be found") || !strings.Contains(out, "/epaper/static/epaper.css") {
		t.Errorf("404 page: %s", out)
	}
}
