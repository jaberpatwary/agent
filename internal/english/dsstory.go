package english

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// The e-paper made from The Daily Star's own website (DS_EPAPER=true, the
// local copy only): every story the site publishes is read whole, as the site
// has it — its headline, kicker, byline, photo and every paragraph — and set
// on the pages of the desk it comes from, as The Daily Star's printed paper
// sets them (see the steps in dsfetch.go and after).

// DSStory is one story of The Daily Star's website, as the site has it.
type DSStory struct {
	ID           uuid.UUID `gorm:"type:uuid;primaryKey"`
	URL          string    `gorm:"size:600;uniqueIndex"`
	Path         string    `gorm:"size:120;index"` // the site's section: "news/bangladesh"
	Desk         string    `gorm:"size:40;index"`  // one of the desks below
	DeskSure     bool      // false: the desk was guessed from the story's words (the editor agent may move it)
	DeskAI       string    `gorm:"size:40"` // the desk the AI night editor put it on (dseditor.go); it stands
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

	score float64 // how much it counts on the day's edition (dsedition.go)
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
	deskNational  = "national"  // the news desk's national stories: front page, page 2, back page
	deskCity      = "city"      // Dhaka: the City page
	deskDistrict  = "district"  // the districts and Chattogram: page 4
	deskWorld     = "world"     // International
	deskEditorial = "editorial" // the paper's editorials
	deskOpinion   = "opinion"   // op-eds and columns
	deskArts      = "arts"      // Arts & Entertainment (Showbiz)
	deskSports    = "sports"
	deskBusiness  = "business" // the Business supplement
	deskHealth    = "health"
	deskSlowReads = "slow-reads" // Geopolitical Insights, In Focus, Unheard Voices, Big Picture
	deskLaw       = "law"        // Law & Our Rights
	deskBooks     = "books"      // Books & Literature
	deskDS        = "ds"         // DS features: My Dhaka, Roundtables, Business Plus
	deskYouth     = "youth"      // Rising Stars, Campus, Next Step
	deskLifestyle = "lifestyle"  // Life & Living
	deskWeekend   = "weekend"    // Weekend Read
	deskPhoto     = "photo"      // the day's photographs
	deskTech      = "tech"       // Tech & Startup
	deskVideo     = "video"      // Star Multimedia: video, no text to print
)

// deskOf is the desk a story of the site's section path comes from. Most
// sections are one desk's; the news desk's own sections (news/bangladesh,
// news/crime-justice …) hold national, Dhaka and district stories alike, told
// apart by the byline's place and the story's words: such a guess is not sure.
func deskOf(path, byline, title, lede string) (desk string, sure bool) {
	p := strings.Trim(strings.ToLower(path), "/")
	top, sub, _ := strings.Cut(p, "/")
	switch {
	case p == "opinion/editorial":
		return deskEditorial, true
	case top == "opinion":
		return deskOpinion, true
	case top == "sports":
		return deskSports, true
	case top == "business":
		return deskBusiness, true
	case top == "culture" && strings.HasPrefix(sub, "books"), top == "books", top == "literature":
		return deskBooks, true
	case top == "culture", top == "entertainment", top == "showbiz", top == "arts-entertainment":
		return deskArts, true
	case top == "life-living", top == "lifestyle":
		return deskLifestyle, true
	case top == "youth", top == "rising-stars", top == "campus", top == "next-step", top == "shout":
		return deskYouth, true
	case top == "weekend-read", top == "star-weekend":
		return deskWeekend, true
	case top == "slow-reads":
		return deskSlowReads, true
	case top == "law-our-rights", top == "law", p == "ds/law-our-rights":
		return deskLaw, true
	case top == "health":
		return deskHealth, true
	case top == "ds":
		return deskDS, true
	case top == "tech-startup", top == "technology", p == "news/technology":
		return deskTech, true
	case top == "star-multimedia":
		return deskVideo, true
	case top == "photo", top == "photos", top == "in-pictures", strings.Contains(sub, "photo"):
		return deskPhoto, true
	case top == "chattogram":
		return deskDistrict, true
	case p == "news/world", top == "world", p == "news/asia", p == "news/south-asia":
		return deskWorld, true
	}
	if place := bylinePlace(byline); place != "" && !dhakaPlace(place) {
		if wire(byline) && !bangladeshPlace(place) {
			return deskWorld, false
		}
		return deskDistrict, true
	}
	if cityStory(title + " " + lede) {
		return deskCity, false
	}
	if titlePlace(title) {
		return deskDistrict, false
	}
	return deskNational, false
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

// reDesk sets again, by the rules above, the desk of every story, so stories
// read before a rule changed follow it too.
func reDesk(db *gorm.DB) {
	var list []DSStory
	db.Select("id", "path", "byline", "title", "lede", "desk", "desk_sure", "desk_ai").Find(&list)
	for _, s := range list {
		if s.DeskAI != "" { // the AI editor's desk stands
			continue
		}
		if d, sure := deskOf(s.Path, s.Byline, s.Title, s.Lede); d != s.Desk || sure != s.DeskSure {
			db.Model(&DSStory{}).Where("id = ?", s.ID).Updates(map[string]any{"desk": d, "desk_sure": sure})
		}
	}
}

// keepEditor keeps, in a story read again, the desk the AI editor gave it.
func keepEditor(s *DSStory, old DSStory) {
	if s.DeskAI = old.DeskAI; s.DeskAI != "" {
		s.Desk, s.DeskSure = s.DeskAI, true
	}
}

// dsDeskPages are the site's pages that list a desk's latest stories, for
// the desks whose stories come once or twice a week: when the sitemap's two
// days hold too few of them, the page prints the latest from these.
var dsDeskPages = map[string][]string{
	deskHealth:    {"/health"},
	deskLaw:       {"/law-our-rights"},
	deskBooks:     {"/books-literature"},
	deskWeekend:   {"/weekend-read"},
	deskYouth:     {"/rising-stars", "/campus", "/youth", "/shout"},
	deskLifestyle: {"/life-living"},
	deskSlowReads: {"/slow-reads"},
	deskDS:        {"/ds/my-dhaka", "/ds/roundtables", "/ds/business-plus"},
	deskTech:      {"/news/technology", "/tech-startup"},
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
