package cron

import "testing"

func TestStoriesGoToTheDailyStarSections(t *testing.T) {
	cases := []struct {
		link, title string
		labels      []string
		want        string
	}{
		{"https://www.prothomalo.com/opinion/column/abc", "সরকারের সামনে কঠিন পথ", nil, "opinion"},
		{"https://www.prothomalo.com/lifestyle/recipe/x", "পুরান ঢাকার নাশতা", nil, "lifestyle"},
		{"https://www.jugantor.com/campus/1183602", "ভর্তি পরীক্ষার ফল প্রকাশ", nil, "education"},
		{"https://samakal.com/agriculture/article/1/x", "আমনের ফলন ভালো", nil, "bangladesh"},
		{"https://samakal.com/whole-country/article/2/y", "সড়কে প্রাণ গেল দুজনের", nil, "bangladesh"},
		{"https://www.ittefaq.com.bd/820846/x", "এইচএসসির ফল", []string{"শিক্ষা"}, "education"},
		{"https://www.jugantor.com/sports/1", "সাকিবের সেঞ্চুরি", nil, "sports"},
		// /economics/ (Jugantor, Risingbd, Samakal) is business, as /economy/ is
		{"https://www.risingbd.com/economics/news/668519", "মিরসরাইয়ে বৈদ্যুতিক গাড়ির উৎপাদন যাত্রা শুরু", nil, "business"},
		{"https://samakal.com/economics/article/388003/x", "নগদের সঙ্গে সম্পর্ক ছিন্ন করার পথে ডাক বিভাগ", nil, "business"},
		{"https://www.jagonews24.com/economy/news/1", "রিজার্ভ বাড়ল", nil, "business"},
		{"https://www.ittefaq.com.bd/827492/x", "স্বর্ণের বাজারে বড় দরপতন, আরও কমার আশঙ্কা", nil, "business"},
	}
	for _, c := range cases {
		labels := append(append([]string(nil), c.labels...), sectionHints(c.link)...)
		if got := classifyItemCategory(c.title, labels, "bangladesh"); got != c.want {
			t.Errorf("%s: got %s, want %s", c.link, got, c.want)
		}
	}
}

func TestHeadlinesFillTheNewSections(t *testing.T) {
	for title, want := range map[string]string{
		"বইমেলায় নতুন উপন্যাস নিয়ে এলেন তরুণ লেখক":           "literature",
		"এইচএসসির ফল প্রকাশ, পাসের হার বেড়েছে":                "education",
		"ঘূর্ণিঝড়ের প্রভাবে উপকূলে টানা বৃষ্টি":               "environment",
		"হুমায়ুন কবির আমন্ত্রণ জানালেন হাতিয়ার সংসদ সদস্যকে": "bangladesh",
		"সাকিবের সেঞ্চুরিতে জয় পেল বাংলাদেশ":                  "sports",
	} {
		if got := classifyItemCategory(title, nil, "bangladesh"); got != want {
			t.Errorf("%q: got %s, want %s", title, got, want)
		}
	}
	if got := classifyItemCategory("x", sectionHints("https://www.prothomalo.com/opinion/analysis/abc"), "bangladesh"); got != "analysis" {
		t.Errorf("an analysis filed under opinion: got %s", got)
	}
}

// A word is a keyword only as itself, with Bangla endings: a clash's
// গোলাগুলি is no goal, a phone's ব্যাটারি no batter; and an outlet of one
// subject outweighs one other word.
// A story's headline in its link (after its number) is not its section.
func TestSectionHintsStopAtTheStoryNumber(t *testing.T) {
	link := "https://www.ittefaq.com.bd/826115/সর্বোচ্চ-উইকেটের-বিশ্ব-রেকর্ড-গড়লেন-মোস্তাফিজ"
	if h := sectionHints(link); len(h) != 0 {
		t.Fatalf("hints %q, want none", h)
	}
	if got := classifyItemCategory("টি-টোয়েন্টি ক্রিকেটে পেসারদের মধ্যে উইকেট শিকারের বিশ্বরেকর্ড মোস্তাফিজের", sectionHints(link), "bangladesh"); got != "sports" {
		t.Fatalf("got %q, want sports", got)
	}
	if h := sectionHints("https://samakal.com/bangladesh/article/123/x-y"); len(h) != 2 || h[0] != "bangladesh" {
		t.Fatalf("samakal hints %q", h)
	}
}
func TestKeywordsAreWholeWords(t *testing.T) {
	for _, c := range []struct{ title, feed, want string }{
		{"উখিয়ায় যুবদলের দুই গ্রুপের সংঘর্ষ ও গোলাগুলি: অস্ত্রসহ আটক ৪", "bangladesh", "bangladesh"},
		{"৮০০০ এমএএইচ ব্যাটারি নিয়ে বাংলাদেশে ভিভো ওয়াই৩২", "technology", "technology"},
		{"দীর্ঘ ব্যাটারি ব্যাকআপ নিয়ে রিয়েলমি সি১০০", "technology", "technology"},
		{"তাওহীদ হৃদয়ের ডাবল সেঞ্চুরিতে ওয়েস্ট ইন্ডিজের বিপক্ষে লিড পেল বাংলাদেশ", "bangladesh", "sports"},
		{"ব্যাটারদের ব্যর্থতায় সিরিজ হার", "bangladesh", "sports"},
		{"হালুয়াঘাটে বিএসএফের গুলিতে এক বাংলাদেশী কৃষক আহত", "bangladesh", "bangladesh"},
		{"সার্বিয়ার বিস্ফোরক কারখানায় ধারাবাহিক বিস্ফোরণ: আহত ৭০০", "bangladesh", "international"},
		{"রূপপুরে ১০ দিনে ৩ রুশ প্রকৌশলীর প্রাণহানি, ৯ বছরে মোট মৃত্যু ৫১", "bangladesh", "bangladesh"},
		{"সাফ সেমিফাইনাল: লঙ্কানদের চমকে দেওয়া গতির লড়াইয়ে আজ পাকিস্তানের মুখোমুখি বাংলাদেশ", "bangladesh", "sports"},
		{"টি-টোয়েন্টি ক্রিকেটে পেসারদের মধ্যে উইকেট শিকারের বিশ্বরেকর্ড মোস্তাফিজের", "bangladesh", "sports"},
		{"বিএনপির সমাবেশ ঘিরে ঢাকায় সংঘর্ষ", "international", "bangladesh"},
	} {
		if got := classifyItemCategory(c.title, nil, c.feed); got != c.want {
			t.Errorf("%q (%s): %s, want %s", c.title, c.feed, got, c.want)
		}
	}
}
