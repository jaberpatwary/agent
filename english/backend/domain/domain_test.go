package domain

import (
	"testing"
)

func TestClassifyReadsTheAddressThenTheHeadline(t *testing.T) {
	cases := []struct{ link, title, section, sub string }{
		{"https://www.thedailystar.net/news/bangladesh/politics/news/bnp-rally-4322481", "BNP plans rally", "news", "politics"},
		{"https://www.thedailystar.net/sports/cricket/news/tigers-win-1", "Tigers win", "sports", "cricket"},
		{"https://www.tbsnews.net/economy/stocks/dse-falls-123", "DSE falls", "business", "economy"},
		{"https://www.dhakatribune.com/world/asia/123/india-votes", "India votes", "news", "world"},
		{"https://en.prothomalo.com/opinion/editorial/abc", "Our view", "opinion", "editorial"},
		{"https://www.newagebd.net/post/film/322747/robert-pattinson-bond", "Pattinson is the new Bond", "culture", "tv-film"},
		{"https://www.observerbd.com/news/550000", "Fire guts 20 shops in Old Dhaka", "news", "accidents-and-fires"},
		{"https://www.observerbd.com/news/550001", "Court sentences two to death for murder", "news", "crime-justice"},
		{"https://www.observerbd.com/news/550002", "Litton's century keeps Tigers alive in ODI", "sports", "cricket"},
		{"https://www.observerbd.com/news/550003", "Adviser opens new bridge", "news", "governance"},
		// Party names are not football, and a protest is not a cricket Test.
		{"https://www.dhakatribune.com/bangladesh/nation/424829/awami-league-back", "Awami League back on Gopalganj streets despite security clampdown", "news", "politics"},
		{"https://www.thedailystar.net/bangladesh/local-news/4ryl7w040n", "Banned Awami League activists break into locked Tungipara office for meeting", "news", "politics"},
		{"https://www.dhakatribune.com/bangladesh/government-affairs/424896/zahed", "Zahed: Govt monitoring public servants with Awami League links", "news", "politics"},
		{"https://www.thedailystar.net/bangladesh/local-news/xu9rii0mod", "Workers halt operations at 2 Chittagong port terminals, stage protest", "news", "governance"},
		{"https://www.observerbd.com/news/550004", "Premier League: Arsenal score late goals to go top", "sports", "football"},
		{"https://www.observerbd.com/news/550005", "Bangladesh name squad for first Test against India", "sports", "cricket"},
	}
	for _, c := range cases {
		sec, sub := Classify(c.link, c.title)
		if sec != c.section || sub != c.sub {
			t.Errorf("%s %q => %s/%s, want %s/%s", c.link, c.title, sec, sub, c.section, c.sub)
		}
	}
}

func TestHeadlineWordsAreWholeWords(t *testing.T) {
	for _, c := range []struct {
		text, word string
		want       bool
	}{
		{" mass protest in dhaka ", "test", false},
		{" first test today ", "test", true},
		{" two goals in ten minutes ", "goal", true},
		{" used cars ", "us ", false},
		{" us sanctions ", "us ", true},
		{" two sentenced to death ", "sentenc*", true},
		{" washington talks ", "ton ", false},
		{" police arrested three ", "arrest", true},
		{" a great threat ", "eat", false},
	} {
		if got := hasWord(c.text, c.word); got != c.want {
			t.Errorf("hasWord(%q, %q) = %v", c.text, c.word, got)
		}
	}
}

func TestOutletLogosAreNotPhotos(t *testing.T) {
	for _, u := range []string{"https://images.thedailystar.net/sites/default/files/uploads/2023/06/18/ds-logo-share.jpeg", "https://x.com/default-image.png"} {
		if !PlaceholderImage(u) {
			t.Errorf("%s taken for a photo", u)
		}
	}
	if PlaceholderImage("https://www.thedailystar.net/sites/default/files/styles/big_201/public/images/2026/11/16/rally.jpg") {
		t.Error("a real photo was taken for a logo")
	}
}

func TestPaidContentIsNotNews(t *testing.T) {
	if !Advertorial("Promotional Content: Shah Cement launches Water Shield") {
		t.Error("promotional content taken for news")
	}
	if Advertorial("Cement exports rise 12%") {
		t.Error("a news headline taken for an advert")
	}
}

func TestStrayBackslashesGo(t *testing.T) {
	a := Article{Title: `Minister says \"no pressure\"`, Summary: "Plain.", Content: `<p>duties. \&#34;She keeps saying she will return.\&#34; It\&#39;s</p>`}
	a.AfterFind(nil)
	if a.Title != `Minister says "no pressure"` || a.Content != `<p>duties. &#34;She keeps saying she will return.&#34; It&#39;s</p>` || a.Summary != "Plain." {
		t.Errorf("got %q / %q / %q", a.Title, a.Summary, a.Content)
	}
}

