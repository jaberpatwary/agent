package english

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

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

func TestEmailAndPassword(t *testing.T) {
	for e, ok := range map[string]bool{"reader@example.com": true, "a.b+c@mail.example.bd": true, "no-at.example.com": false,
		"two@@example.com": false, "space @example.com": false, "x@localhost": false, "Name <x@example.com>": false} {
		if validEmail(e) != ok {
			t.Errorf("validEmail(%q) = %v", e, !ok)
		}
	}
	if normEmail("  Reader@Example.COM ") != "reader@example.com" {
		t.Error("an email is kept in small letters, without spaces")
	}
	for _, c := range []struct{ p, again, want string }{
		{"short", "short", "short"}, {"long enough", "long enough", ""}, {"long enough", "long enougH", "mismatch"},
		{strings.Repeat("x", 73), strings.Repeat("x", 73), "long"},
	} {
		if got := passwordProblem(c.p, c.again); got != c.want {
			t.Errorf("passwordProblem(%q) = %q, want %q", c.p, got, c.want)
		}
	}
	for _, p := range []string{"01711623910", "+880 1711-623910"} {
		if !phoneRe.MatchString(p) {
			t.Errorf("%q is a mobile number", p)
		}
	}
	if phoneRe.MatchString("call me") {
		t.Error("words are no mobile number")
	}
}

// Eight wrong passwords in a quarter of an hour, and the ninth try waits.
func TestLimiter(t *testing.T) {
	l := newLimiter()
	for i := 0; i < 8; i++ {
		if !l.allow("em:x", 8, 15*time.Minute) {
			t.Fatalf("try %d refused", i+1)
		}
		l.hit("em:x")
	}
	if l.allow("em:x", 8, 15*time.Minute) {
		t.Error("the ninth try is let through")
	}
	if !l.allow("em:y", 8, 15*time.Minute) {
		t.Error("another email is held up")
	}
	l.reset("em:x")
	if !l.allow("em:x", 8, 15*time.Minute) {
		t.Error("a sign-in that worked starts the count again")
	}
}

func TestPlans(t *testing.T) {
	if p, ok := planByID(5); !ok || p.Taka != 350 || p.Days != 90 {
		t.Errorf("plan 5: %+v", p)
	}
	if _, ok := planByID(2); ok {
		t.Error("there is no plan 2")
	}
	if planOf("13") == nil || planOf("x") != nil || planOf("") != nil {
		t.Error("planOf")
	}
}

// Google: the reader is sent there with this site's address to come back
// to; the answer's code gives the account's id and email.
func TestOAuth(t *testing.T) {
	var gotForm url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			r.ParseForm()
			gotForm = r.Form
			w.Write([]byte(`{"access_token":"tok-1","token_type":"Bearer"}`))
		case "/userinfo":
			if r.Header.Get("Authorization") != "Bearer tok-1" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(`{"sub":"g-42","email":"Reader@Example.com","email_verified":true,"name":"A Reader"}`))
		case "/me":
			if r.URL.Query().Get("access_token") != "tok-1" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(`{"id":"fb-7","name":"F Reader"}`))
		}
	}))
	defer srv.Close()
	g := oauthApp{name: "google", id: "cid", secret: "sec", authURL: srv.URL + "/auth", tokenURL: srv.URL + "/token",
		userURL: srv.URL + "/userinfo", scope: "openid email profile"}
	start, _ := url.Parse(g.startURL("http://localhost:8081/epaper/auth/google/callback", "st"))
	q := start.Query()
	if q.Get("client_id") != "cid" || q.Get("state") != "st" || q.Get("response_type") != "code" ||
		q.Get("redirect_uri") != "http://localhost:8081/epaper/auth/google/callback" {
		t.Errorf("start %s", start)
	}
	id, email, name, err := g.who("code-1", "http://localhost:8081/epaper/auth/google/callback")
	if err != nil || id != "g-42" || email != "reader@example.com" || name != "A Reader" {
		t.Errorf("google: %q %q %q %v", id, email, name, err)
	}
	if gotForm.Get("code") != "code-1" || gotForm.Get("client_secret") != "sec" {
		t.Errorf("token form %v", gotForm)
	}
	// Facebook: the token by GET, the account by its token; no email given.
	f := oauthApp{name: "facebook", id: "app", secret: "sec", tokenURL: srv.URL + "/token", userURL: srv.URL + "/me?fields=id,name,email"}
	id, email, _, err = f.who("code-2", "http://localhost:8081/epaper/auth/facebook/callback")
	if err != nil || id != "fb-7" || email != "" {
		t.Errorf("facebook: %q %q %v", id, email, err)
	}
}

// Every page of the panel draws, with its form token and fields.
func TestAccountPagesDraw(t *testing.T) {
	now := time.Date(2026, 11, 28, 10, 0, 0, 0, dhaka)
	r := &Reader{ID: uuid.New(), Email: "reader@example.com", Name: "A Reader"}
	p, _ := planByID(5)
	base := func(extra map[string]any) map[string]any {
		d := map[string]any{"Token": strings.Repeat("a", 64), "Today": now, "Plans": readerPlans, "Paywall": true}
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
		{"en_ep_login.html", base(map[string]any{"Reader": r, "Sub": &Subscription{}, "Until": now.AddDate(0, 1, 0)}),
			[]string{"Signed in as", "A Reader", "28 December 2026", "Read today's ePaper", "/epaper/logout"}},
		{"en_ep_register.html", base(map[string]any{"Plan": &p, "Form": map[string]string{"Name": "A <b>Reader</b>"}}),
			[]string{"Create your account", "3 Months Access", `name="plan" value="5"`, "A &lt;b&gt;Reader&lt;/b&gt;", "new-password"}},
		{"en_ep_forgot.html", base(map[string]any{}), []string{"Forgot your password?", "Send the link"}},
		{"en_ep_reset.html", base(map[string]any{"Reset": strings.Repeat("b", 64)}), []string{"Set a new password", strings.Repeat("b", 64)}},
		{"en_ep_subscribe.html", base(map[string]any{"Reader": r, "Plan": &p, "Payment": "test", "From": now, "To": now.AddDate(0, 0, 90)}),
			[]string{"3 Months Access", "350", "26 February 2027", "Test payment", "Pay 350"}},
		{"en_ep_editor.html", base(map[string]any{"Dates": []string{"2026-11-28"},
			"Note":   DSEditorNote{Date: "2026-11-28", Model: "gemini/x", Reviewed: true, UpdatedAt: now},
			"Front":  []struct{ Title, URL, Desk, From string }{{"Lead story", "https://www.thedailystar.net/a", "national", ""}},
			"Moved":  []struct{ Title, URL, Desk, From string }{{"Mosquito menace", "https://www.thedailystar.net/b", "city", "national"}},
			"Issues": []dsIssue{{Page: 4, Story: "Fire twice", Kind: "duplicate", Note: "same fire"}}}),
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
