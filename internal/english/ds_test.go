package english

import (
	"strings"
	"testing"
)

// Each story goes to the desk whose pages print it, as The Daily Star's
// printed paper does (cases from the site's stories of 26–28 Nov 2026).
func TestDeskOf(t *testing.T) {
	cases := []struct {
		path, byline, title, lede string
		desk                      string
	}{
		{"opinion/editorial", "", "Act now to curb antibiotic resistance", "", deskEditorial},
		{"opinion/views", "Altaf Parvez", "Bangladesh’s problems are rooted in systemic inequalities", "", deskOpinion},
		{"sports/cricket", "AFP, Sydney", "Lyon dropped from Australia Test squad", "", deskSports},
		{"business/organisation-news", "Star Business Desk", "KFC Bangladesh opens 50th restaurant in Dhaka", "", deskBusiness},
		{"culture/books-literature", "Nazia Manzoor", "The unspoken and misheard", "", deskBooks},
		{"culture/books", "Subhoranjan Dasgupta", "Mahasweta Devi on literature", "", deskBooks},
		{"culture/entertainment", "Arts & Entertainment Desk", "Australian WWE star Bronson Reed dies at 38", "", deskArts},
		{"life-living/travel", "Zawad Arif Arian", "Planning an international holiday?", "", deskLifestyle},
		{"rising-stars/news", "Shoumik Zubyer", "Metacognition and systems thinking", "", deskYouth},
		{"campus/news", "", "NSU School of Business and Economics earns accreditation", "", deskYouth},
		{"youth/careers", "Mokammel Shuvo", "The sea shaped Nasima’s childhood", "", deskYouth},
		{"weekend-read/news", "Pinaki Roy", "Against the tide, for the children of Tindu", "", deskWeekend},
		{"slow-reads/big-picture", "Karar Zunaid Ahsan", "The dangers of a fragmented health system", "", deskSlowReads},
		{"ds/my-dhaka", "Jawwad Sami Neogi", "The making of an archive", "", deskDS},
		{"ds/law-our-rights", "", "Rights of the accused", "", deskLaw},
		{"health/news", "", "Beyond TB: the hidden danger of a lingering cough", "", deskHealth},
		{"news/technology", "Tech & Startup Desk", "WhatsApp users can now schedule messages", "", deskTech},
		{"star-multimedia/news", "", "How much further could gold prices drop?", "", deskVideo},
		{"chattogram/news", "Staff Correspondent, Ctg", "20 brokers fined Tk 2.59 lakh at CMCH", "", deskDistrict},
		{"news/world", "Reuters", "Canada's top court upholds Quebec law", "", deskWorld},
		{"news/news", "AFP, Paris", "Marquez to end storied career", "", deskWorld},
		{"news/crime-justice", "Our Correspondent, Lalmonirhat", "Two held over auto-rickshaw driver’s death", "", deskDistrict},
		{"news/politics", "Staff Correspondent, Ctg", "‘We won’t accept any foreign hegemony’", "", deskDistrict},
		{"news/news", "BSS, Rajshahi", "Mango growers count losses", "", deskDistrict},
		{"news/news", "BSS, Dhaka", "PM joins National University principals' conference", "", deskNational},
		{"news/crime-justice", "Staff Correspondent", "Hotel manager hacked to death in Wari", "", deskCity},
		{"news/bangladesh", "Shaheen Mollah", "Last week’s rain nearly doubles veggie prices", "Prices of most vegetables have nearly doubled in the capital’s kitchen markets", deskCity},
		{"news/politics", "Staff Correspondent", "Month of victory: BNP, Jamaat, NCP line up rallies to resist sabotage", "", deskNational},
		{"news/news", "FM Mizanur Rahaman", "Chattogram traffic police put on night duty amid sabotage fears", "", deskDistrict},
		{"news/bangladesh", "Mahmudul Hasan", "Meta plans own setup in Bangladesh", "", deskNational},
	}
	for _, c := range cases {
		if got, _ := deskOf(c.path, c.byline, c.title, c.lede); got != c.desk {
			t.Errorf("%s / %q / %q: desk %q, want %q", c.path, c.byline, c.title, got, c.desk)
		}
	}
}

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
	order, picks, err := homeOrder(page)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{dsSite + "/news/politics/news/month-victory-4334856", dsSite + "/news/bangladesh/news/childrens-homes-short-care-4334846",
		dsSite + "/sports/cricket/news/can-mustafizur-turn-the-tide-4334621", dsSite + "/opinion/views/news/getting-our-industrial-policy-right-4333296"}
	if strings.Join(order, " ") != strings.Join(want, " ") {
		t.Errorf("order %v", order)
	}
	if len(picks) != 1 || !picks[want[3]] {
		t.Errorf("picks %v", picks)
	}
	if homeWeight(1) != 1 || homeWeight(5) != 0.5 {
		t.Errorf("weights %v %v", homeWeight(1), homeWeight(5))
	}
}

func TestParseDSPage(t *testing.T) {
	s, err := parseDSPage(dsPageHTML, "https://www.thedailystar.net/news/politics/news/bnp-jamaat-ncp-line-rallies-4334000")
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
	if s.Desk != deskNational {
		t.Errorf("desk %q", s.Desk)
	}
}
