package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	endomain "bangla-news-aggregator/english/backend/domain"
)

// Article is the story as the e-paper draws it: the site's text and photo,
// its byline, kicker and caption; dated when it is older than the edition's
// day (a desk's latest story on a day it had nothing new).
func (s DSStory) Article(day time.Time) endomain.Article {
	a := endomain.Article{ID: s.ID, Title: s.Title, Summary: s.Lede, Content: s.Body, ImageURL: s.Photo, SourceName: "The Daily Star",
		SourceURL: s.URL, Section: s.Desk, PublishedAt: s.PublishedAt, CreatedAt: s.CreatedAt,
		Byline: s.Byline, Kicker: s.Kicker, PhotoCaption: s.PhotoCaption, FromDS: true}
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, endomain.Dhaka).AddDate(0, 0, -1)
	if s.PublishedAt.Before(start) {
		a.Dated = strings.ToUpper(s.PublishedAt.In(endomain.Dhaka).Format("2 January 2006"))
	}
	return a
}

const (
	DSSite    = "https://www.thedailystar.net"
	DSSitemap = DSSite + "/googlenews.xml"
)

// DSRank is how a story of the site stood on its home page.
type DSRank struct {
	URL       string  `gorm:"size:600;primaryKey"`
	Best      int     // its best place on the home page (1 = the first story)
	Seen      int     // how many readings of the home page showed it
	Score     float64 // the weights of its places, summed
	Pick      bool    // in the Editor's Pick list
	FirstSeen time.Time
	LastSeen  time.Time
}

func (DSRank) TableName() string { return "ds_ranks" }

// homeWeight is the weight of a place on the home page: 1 for the first,
// half for the fifth, less below.
func HomeWeight(place int) float64 { return 1 / (1 + float64(place-1)/4) }

// DSStory is one story of The Daily Star's website, as the site has it.
type DSStory struct {
	ID           uuid.UUID `gorm:"type:uuid;primaryKey"`
	URL          string    `gorm:"size:600;uniqueIndex"`
	Path         string    `gorm:"size:120;index"` // the site's section: "news/bangladesh"
	Desk         string    `gorm:"size:40;index"`  // one of the desks below
	DeskSure     bool      // false: the desk was guessed from the story's words (the editor agent may move it)
	DeskAI       string    `gorm:"size:40"` // the desk the AI night editor put it on (usecase/editor.go); it stands
	Kicker       string    `gorm:"size:300"`
	Title        string    `gorm:"size:600"`
	Lede         string    `gorm:"type:text"` // the site's summary of the story (its description)
	Byline       string    `gorm:"size:400"`  // as the site credits it: "Our Correspondent, Gazipur"
	Body         string    `gorm:"type:text"` // every paragraph, subhead, quote, list and photo of the story, as clean HTML
	Chars        int       // the length of the story's text
	Photo        string    `gorm:"size:1000"` // the lead photo, at its full size
	PhotoCaption string    `gorm:"size:1000"`
	PublishedAt  time.Time `gorm:"index"`
	Updated      string    `gorm:"size:60"` // the site's "Updated" line, as it reads
	Rules        int       // the version of the reading rules it was read by (dsReadRules)
	FetchedAt    time.Time
	CreatedAt    time.Time

	Score float64 `gorm:"-" json:"-"` // how much it counts on the day's edition (dsedition.go)
}

func (DSStory) TableName() string { return "ds_stories" }

// BeforeCreate gives a story an id.
func (s *DSStory) BeforeCreate(*gorm.DB) error {
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	return nil
}

// The desks whose stories the paper prints, each on its own pages (see
// epbeta, The Daily Star's own e-paper).
const (
	DeskNational  = "national"  // the news desk's national stories: front page, page 2, back page
	DeskCity      = "city"      // Dhaka: the City page
	DeskDistrict  = "district"  // the districts and Chattogram: page 4
	DeskWorld     = "world"     // International
	DeskEditorial = "editorial" // the paper's editorials
	DeskOpinion   = "opinion"   // op-eds and columns
	DeskArts      = "arts"      // Arts & Entertainment (Showbiz)
	DeskSports    = "sports"
	DeskBusiness  = "business" // the Business supplement
	DeskHealth    = "health"
	DeskSlowReads = "slow-reads" // Geopolitical Insights, In Focus, Unheard Voices, Big Picture
	DeskLaw       = "law"        // Law & Our Rights
	DeskBooks     = "books"      // Books & Literature
	DeskDS        = "ds"         // DS features: My Dhaka, Roundtables, Business Plus
	DeskYouth     = "youth"      // Rising Stars, Campus, Next Step
	DeskLifestyle = "lifestyle"  // Life & Living
	DeskWeekend   = "weekend"    // Weekend Read
	DeskPhoto     = "photo"      // the day's photographs
	DeskTech      = "tech"       // Tech & Startup
	DeskVideo     = "video"      // Star Multimedia: video, no text to print
)

// deskOf is the desk a story of the site's section path comes from. Most
// sections are one desk's; the news desk's own sections (news/bangladesh,
// news/crime-justice …) hold national, Dhaka and district stories alike, told
// apart by the byline's place and the story's words: such a guess is not sure.
func DeskOf(path, byline, title, lede string) (desk string, sure bool) {
	p := strings.Trim(strings.ToLower(path), "/")
	top, sub, _ := strings.Cut(p, "/")
	switch {
	case p == "opinion/editorial":
		return DeskEditorial, true
	case top == "opinion":
		return DeskOpinion, true
	case top == "sports":
		return DeskSports, true
	case top == "business":
		return DeskBusiness, true
	case top == "culture" && strings.HasPrefix(sub, "books"), top == "books", top == "literature":
		return DeskBooks, true
	case top == "culture", top == "entertainment", top == "showbiz", top == "arts-entertainment":
		return DeskArts, true
	case top == "life-living", top == "lifestyle":
		return DeskLifestyle, true
	case top == "youth", top == "rising-stars", top == "campus", top == "next-step", top == "shout":
		return DeskYouth, true
	case top == "weekend-read", top == "star-weekend":
		return DeskWeekend, true
	case top == "slow-reads":
		return DeskSlowReads, true
	case top == "law-our-rights", top == "law", p == "ds/law-our-rights":
		return DeskLaw, true
	case top == "health":
		return DeskHealth, true
	case top == "ds":
		return DeskDS, true
	case top == "tech-startup", top == "technology", p == "news/technology":
		return DeskTech, true
	case top == "star-multimedia":
		return DeskVideo, true
	case top == "photo", top == "photos", top == "in-pictures", strings.Contains(sub, "photo"):
		return DeskPhoto, true
	case top == "chattogram":
		return DeskDistrict, true
	case p == "news/world", top == "world", p == "news/asia", p == "news/south-asia":
		return DeskWorld, true
	}
	if place := bylinePlace(byline); place != "" && !dhakaPlace(place) {
		if wire(byline) && !bangladeshPlace(place) {
			return DeskWorld, false
		}
		return DeskDistrict, true
	}
	if cityStory(title + " " + lede) {
		return DeskCity, false
	}
	if titlePlace(title) {
		return DeskDistrict, false
	}
	return DeskNational, false
}

// titlePlace: a headline naming a district or town outside Dhaka
// ("Chattogram traffic police put on night duty").
func titlePlace(title string) bool {
	for _, w := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r == '\'' || r == '’')
	}) {
		w = strings.TrimSuffix(strings.TrimSuffix(w, "'s"), "’s")
		if w != "dhaka" && exactPlace(w) {
			return true
		}
	}
	return false
}

func exactPlace(w string) bool {
	for _, d := range bdPlaces {
		if w == d {
			return true
		}
	}
	return false
}

// keepEditor keeps, in a story read again, the desk the AI editor gave it.
func KeepEditor(s *DSStory, old DSStory) {
	if s.DeskAI = old.DeskAI; s.DeskAI != "" {
		s.Desk, s.DeskSure = s.DeskAI, true
	}
}

// dsDeskPages are the site's pages that list a desk's latest stories, for
// the desks whose stories come once or twice a week: when the sitemap's two
// days hold too few of them, the page prints the latest from these.
var DSDeskPages = map[string][]string{
	DeskHealth:    {"/health"},
	DeskLaw:       {"/law-our-rights"},
	DeskBooks:     {"/books-literature"},
	DeskWeekend:   {"/weekend-read"},
	DeskYouth:     {"/rising-stars", "/campus", "/youth", "/shout"},
	DeskLifestyle: {"/life-living"},
	DeskSlowReads: {"/slow-reads"},
	DeskDS:        {"/ds/my-dhaka", "/ds/roundtables", "/ds/business-plus"},
	DeskTech:      {"/news/technology", "/tech-startup"},
}

// bylinePlace is the place a byline gives: "Our Correspondent, Gazipur" →
// "Gazipur"; "Staff Correspondent, Ctg" → "Ctg"; "" when it gives none.
func bylinePlace(byline string) string {
	for _, part := range strings.Split(byline, "|") {
		if _, place, ok := strings.Cut(part, ","); ok {
			if place = strings.TrimSpace(place); place != "" {
				return place
			}
		}
	}
	return ""
}

func dhakaPlace(place string) bool {
	p := strings.ToLower(place)
	return p == "dhaka" || strings.HasPrefix(p, "dhaka ")
}

// wire: a news agency's byline (AFP, Reuters …), whose place is where the
// story happened, mostly abroad.
func wire(byline string) bool {
	b := strings.ToUpper(byline)
	for _, w := range []string{"AFP", "REUTERS", "AP,", "AGENCIES", "ANI", "PTI", "XINHUA", "BBC", "CNN"} {
		if strings.Contains(b, w) {
			return true
		}
	}
	return false
}

// bangladeshPlace: a district or town of Bangladesh an agency may date a
// story from (BSS, Rajshahi).
func bangladeshPlace(place string) bool {
	p := strings.ToLower(place)
	for _, d := range bdPlaces {
		if strings.HasPrefix(p, d) {
			return true
		}
	}
	return false
}

var bdPlaces = strings.Fields(`dhaka chattogram ctg chittagong cox rajshahi khulna sylhet barishal barisal rangpur mymensingh comilla cumilla gazipur narayanganj savar
	bogura bogra jessore jashore dinajpur pabna tangail faridpur noakhali feni kushtia jamalpur sirajganj natore naogaon chapainawabganj joypurhat thakurgaon
	panchagarh nilphamari lalmonirhat kurigram gaibandha sherpur netrokona kishoreganj munshiganj manikganj narsingdi gopalganj madaripur shariatpur rajbari
	magura narail jhenaidah chuadanga meherpur satkhira bagerhat pirojpur jhalakathi bhola patuakhali barguna habiganj moulvibazar sunamganj brahmanbaria
	chandpur lakshmipur bandarban rangamati khagrachhari teknaf ukhiya bhashan`)

// cityStory: a story of Dhaka city, by the city's own places and offices
// named in its headline or summary (the capital's districts, its city
// corporations, Wasa, Rajuk, the metro rail …).
func cityStory(s string) bool {
	l := " " + strings.ToLower(s) + " "
	for _, w := range cityWords {
		if strings.Contains(l, w) {
			return true
		}
	}
	return false
}

var cityWords = []string{
	"in the capital", "capital's", "capital’s", "dhaka city", "dhaka's streets", "dhaka’s streets", "old dhaka",
	" dncc", " dscc", "dhaka north city", "dhaka south city", " wasa", " rajuk", "metro rail", "dhaka elevated expressway",
	" mirpur", " gulshan", " banani", " dhanmondi", " uttara", " mohammadpur", " karwan bazar", " kawran bazar", " motijheel",
	" jatrabari", " wari", " badda", " rampura", " tejgaon", " shahbagh", " farmgate", " paltan", " lalbagh", " hatirjheel",
	" malibagh", " khilgaon", " mohakhali", " bashundhara", " kamrangirchar", " chawkbazar", " gabtoli", " sayedabad",
	" mugda", " demra", " shyamoli", " agargaon", " azimpur", " sadarghat", " buriganga", " moghbazar", " shantinagar",
	" khilkhet", " pallabi", " kafrul", " cantonment", " kalabagan", " new market", " hazaribagh", " sutrapur", " kotwali",
}
