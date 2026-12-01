package domain

import (
	"time"
)

func NotOpinion(a Article) bool { return a.Section != "opinion" }

// Sub is a sub-section of The Daily Star's English site.
type Sub struct{ Key, Label string }

// Section is a top menu entry and its sub-Sections, as on www.thedailystar.net.
type Section struct {
	Key, Label string
	Subs       []Sub
}

var Sections = []Section{
	{"news", "News", []Sub{{"politics", "Politics"}, {"governance", "Governance"}, {"crime-justice", "Crime and Justice"}, {"accidents-and-fires", "Accidents and Fires"}, {"technology", "Technology"}, {"education", "Education"}, {"healthcare", "Healthcare"}, {"environment", "Environment"}, {"world", "World"}}},
	{"opinion", "Opinion", []Sub{{"editorial", "Editorial"}, {"views", "Views"}, {"interviews", "Interviews"}, {"tribute", "Tribute"}}},
	{"business", "Business", []Sub{{"economy", "Economy"}, {"agriculture", "Agriculture"}, {"industries", "Industry"}, {"startups", "Startups"}, {"global-economy", "Global Economy"}}},
	{"sports", "Sports", []Sub{{"cricket", "Cricket"}, {"football", "Football"}, {"more-sports", "More Sports"}, {"tennis", "Tennis"}}},
	{"lifestyle", "Lifestyle", []Sub{{"fashion-beauty", "Fashion"}, {"relationships-family", "Relationships"}, {"health-fitness", "Health and Wellness"}, {"food-recipes", "Food and Recipe"}, {"travelogue", "Travelogue"}}},
	{"culture", "Culture", []Sub{{"entertainment", "Entertainment"}, {"books-literature", "Books and Literature"}, {"heritage", "Heritage"}, {"tv-film", "TV & Film"}, {"music", "Music"}, {"theatre-arts", "Theatre & Arts"}}},
	{"slow-reads", "Slow Reads", []Sub{{"focus", "In Focus"}, {"geopolitical-insights", "Geopolitical Insights"}, {"big-picture", "Big Picture"}, {"unheard-voices", "Unheard Voices"}, {"wisdom", "Wisdom"}}},
	{"youth", "Youth", []Sub{{"academics", "Academics"}, {"career-skills", "Career and Skills"}, {"campus-life", "Campus Life"}, {"off-campus", "Off Campus"}, {"pop-culture", "Pop Culture"}}},
	{"ds", "Ds+", []Sub{{"business-plus", "Business +"}, {"investigative-stories", "Investigative Stories"}, {"roundtables", "Roundtables"}, {"supplements", "Supplements"}, {"law-our-rights", "Law & Our Rights"}, {"my-dhaka", "My Dhaka"}}},
}

// sectionAliases: the site uses more than one address for some Sections.
var sectionAliases = map[string]string{"life-living": "lifestyle"}

// subAliases maps the site's other sub-section addresses to ours.
var subAliases = map[string]string{"fashion": "fashion-beauty"}

func FindSection(key string) (Section, bool) {
	if a, ok := sectionAliases[key]; ok {
		key = a
	}
	for _, s := range Sections {
		if s.Key == key {
			return s, true
		}
	}
	return Section{}, false
}

func FindSub(s Section, key string) (Sub, bool) {
	if a, ok := subAliases[key]; ok {
		key = a
	}
	for _, sub := range s.Subs {
		if sub.Key == key {
			return sub, true
		}
	}
	return Sub{}, false
}

// sectionLabel and subLabel name a story's place for its card ("Cricket").
func SectionLabel(key string) string {
	if s, ok := FindSection(key); ok {
		return s.Label
	}
	return "News"
}

func SubLabel(section, sub string) string {
	if s, ok := FindSection(section); ok {
		if b, ok := FindSub(s, sub); ok {
			return b.Label
		}
		return s.Label
	}
	return "News"
}

var Dhaka = time.FixedZone("Asia/Dhaka", 6*3600)
