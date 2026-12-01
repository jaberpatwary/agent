package gateway

import (
	"image"
	"image/color"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"bangla-news-aggregator/epaper/backend/domain"
)

// A story page of the site, as it is built (Nov 2026): the reader takes the
// story whole and nothing of the page around it.
const dsPageHTML = `<html><head><meta name="description" content="The lede."></head><body>
<div class="block-most-viewed"><span class="color-red"></span><a href="/x">Another story</a></div>
<div class="title"><span class="color-red">Month of victory</span> <h1 class="mb-[20px]">BNP, Jamaat, NCP line up rallies</h1></div>
<div class="block block-rsi-blocks block-article-meta-block"><span class="normal-case"> Published : 27 November 2026 </span>
<span class="normal-case"> Updated : 27 November 2026, 21:10 </span><a href="/news/politics"> POLITICS </a></div>
<div class="block block-rsi-blocks block-author-info-block"><div><span class="font-medium"><a href="/author/x">Staff Correspondent </a></span></div></div>
<div class="block block-rsi-blocks block-news-featured-image"><span class="lg-gallery" data-src="https://www.thedailystar.net/sites/default/files/2026-11/rally.jpg"
 data-sub-html="&lt;div class=&quot;lg-caption&quot;&gt;Photo: Star&lt;/div&gt;"><img src="/sites/default/files/styles/big_1/public/2026-11/rally.jpg.avif"></span>
<div class="image-caption">Photo: Star </div><div class="rsi-dfp-loader"></div></div>
<div class="block block-layout-builder block-field-blocknodenewsbody"><span class="clearfix text-formatted"><p>First paragraph with <b>bold</b> and <a href="/news/x">a link</a>.</p>
<div class="mb-5 hide-for-print"><div class="rsi-dfp-loader"></div></div>
<div class="mb-5 hide-for-print"><div class="google-references-banner"><a href="#"><span>Tap here to add The Daily Star as a trusted source</span></a></div></div>
<p>&nbsp;</p><h3>A subhead</h3><p dir="ltr">Second paragraph.</p>
<div class="related-card-news flex pmb gap-[16px] related-left"><div class="img"><a href="/culture/x-4333886"><img src="https://www.thedailystar.net/sites/default/files/2026-11/x.jpg" alt="x"></a></div>
<div class="text flex-1"><div class="related-more-link"><a href="/culture/x-4333886">Read more</a></div><h3 class="card-title mb-0"><a href="/culture/x-4333886">Another story's headline</a></h3></div></div>
<figure role="group" class="caption caption-drupal-media"><div class="featured-image"><span class="lg-gallery" data-src="/sites/default/files/2026-11/inline.jpg">
<div class="field__label visually-hidden">Image</div><img src="/sites/default/files/styles/big_4/public/2026-11/inline.jpg.avif"></span><div class="image-caption"> </div></div>
<figcaption>Photo: Someone&nbsp;</figcaption></figure>
<blockquote><p>A quote.</p></blockquote><ul><li>One</li><li>Two</li></ul><table><tr><td>A</td><td>B</td></tr></table>
<div class="mb-10 hide-for-print"><h4><a href="https://news.google.com/x">For all latest news, follow The Daily Star's Google News channel.</a></h4></div>
<script>googletag.cmd.push(function(){});</script></span></div>
</body></html>`

// The home page's stories in its order, the Editor's Picks marked, a story
// linked twice counted once, and video pages left out.
func TestHomeOrder(t *testing.T) {
	page := `<html><body>
<div class="block-views-blockheader-top-news"><a href="/star-multimedia/news/what-does-it-mean-4334001">Video</a></div>
<div class="news-section-layout-40"><a href="/news/politics/news/month-victory-4334856">Lead</a><a href="/news/politics/news/month-victory-4334856"><img></a>
<a href="/news/bangladesh/news/childrens-homes-short-care-4334846">Second</a></div>
<a href="/news/bangladesh">Bangladesh</a><a href="https://www.thedailystar.net/sports/cricket/news/can-mustafizur-turn-the-tide-4334621">Third</a>
<div class="block block-rsi-popular block-most-popular"><a href="/opinion/views/news/getting-our-industrial-policy-right-4333296">Pick</a></div>
</body></html>`
	order, picks, err := HomeOrder(page)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{domain.DSSite + "/news/politics/news/month-victory-4334856", domain.DSSite + "/news/bangladesh/news/childrens-homes-short-care-4334846",
		domain.DSSite + "/sports/cricket/news/can-mustafizur-turn-the-tide-4334621", domain.DSSite + "/opinion/views/news/getting-our-industrial-policy-right-4333296"}
	if strings.Join(order, " ") != strings.Join(want, " ") {
		t.Errorf("order %v", order)
	}
	if len(picks) != 1 || !picks[want[3]] {
		t.Errorf("picks %v", picks)
	}
	if domain.HomeWeight(1) != 1 || domain.HomeWeight(5) != 0.5 {
		t.Errorf("weights %v %v", domain.HomeWeight(1), domain.HomeWeight(5))
	}
}

func TestParseDSPage(t *testing.T) {
	s, err := ParseDSPage(dsPageHTML, "https://www.thedailystar.net/news/politics/news/bnp-jamaat-ncp-line-rallies-4334000")
	if err != nil {
		t.Fatal(err)
	}
	if s.Kicker != "Month of victory" || s.Title != "BNP, Jamaat, NCP line up rallies" || s.Path != "news/politics" ||
		s.Byline != "Staff Correspondent" || s.Updated != "27 November 2026, 21:10" || s.Lede != "The lede." ||
		s.Photo != "https://www.thedailystar.net/sites/default/files/2026-11/rally.jpg" || s.PhotoCaption != "Photo: Star" {
		t.Errorf("read %+v", s)
	}
	for _, want := range []string{
		`<p>First paragraph with <b>bold</b> and <a href="https://www.thedailystar.net/news/x" target="_blank" rel="noopener nofollow">a link</a>.</p>`,
		"<h3>A subhead</h3>", "<p>Second paragraph.</p>",
		`<figure><img src="https://www.thedailystar.net/sites/default/files/2026-11/inline.jpg" alt=""><figcaption>Photo: Someone</figcaption></figure>`,
		"<blockquote><p>A quote.</p></blockquote>", "<ul><li>One</li><li>Two</li></ul>", "<p>A | B</p>",
	} {
		if !strings.Contains(s.Body, want) {
			t.Errorf("body lacks %s:\n%s", want, s.Body)
		}
	}
	for _, not := range []string{"Tap here", "Google News", "googletag", "rsi-dfp", ">Image<", "&nbsp;", "<p></p>", "Read more", "Another story's headline", "x.jpg"} {
		if strings.Contains(s.Body, not) {
			t.Errorf("body holds %q", not)
		}
	}
	want := len("First paragraph with bold and a link.") + len("A subhead") + len("Second paragraph.") + len("A quote.") + len("One") + len("Two") + len("A | B")
	if s.Chars != want {
		t.Errorf("chars %d, want %d", s.Chars, want)
	}
	if s.Desk != domain.DeskNational {
		t.Errorf("desk %q", s.Desk)
	}
}

// A photo made smaller keeps its shape and its colours.
func TestShrink(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 400; x++ {
			c := color.RGBA{200, 40, 40, 255}
			if x >= 200 {
				c = color.RGBA{40, 40, 200, 255}
			}
			src.Set(x, y, c)
		}
	}
	got := shrink(src, 100)
	if b := got.Bounds(); b.Dx() != 100 || b.Dy() != 75 {
		t.Fatalf("size %v", b)
	}
	if r, _, bl, _ := got.At(10, 10).RGBA(); r>>8 != 200 || bl>>8 != 40 {
		t.Errorf("left %v", got.At(10, 10))
	}
	if r, _, bl, _ := got.At(90, 60).RGBA(); r>>8 != 40 || bl>>8 != 200 {
		t.Errorf("right %v", got.At(90, 60))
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
	g := OAuthApp{Name: "google", ID: "cid", Secret: "sec", AuthURL: srv.URL + "/auth", TokenURL: srv.URL + "/token",
		UserURL: srv.URL + "/userinfo", Scope: "openid email profile"}
	start, _ := url.Parse(g.StartURL("http://localhost:8081/epaper/auth/google/callback", "st"))
	q := start.Query()
	if q.Get("client_id") != "cid" || q.Get("state") != "st" || q.Get("response_type") != "code" ||
		q.Get("redirect_uri") != "http://localhost:8081/epaper/auth/google/callback" {
		t.Errorf("start %s", start)
	}
	id, email, name, err := g.Who("code-1", "http://localhost:8081/epaper/auth/google/callback")
	if err != nil || id != "g-42" || email != "reader@example.com" || name != "A Reader" {
		t.Errorf("google: %q %q %q %v", id, email, name, err)
	}
	if gotForm.Get("code") != "code-1" || gotForm.Get("client_secret") != "sec" {
		t.Errorf("token form %v", gotForm)
	}
	// Facebook: the token by GET, the account by its token; no email given.
	f := OAuthApp{Name: "facebook", ID: "app", Secret: "sec", TokenURL: srv.URL + "/token", UserURL: srv.URL + "/me?fields=id,name,email"}
	id, email, _, err = f.Who("code-2", "http://localhost:8081/epaper/auth/facebook/callback")
	if err != nil || id != "fb-7" || email != "" {
		t.Errorf("facebook: %q %q %v", id, email, err)
	}
}
