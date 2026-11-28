// Package english is the English edition of the portal: The Daily Star's
// English site (www.thedailystar.net) as a layout, filled with stories from
// Bangladesh's English-language outlets, plus a daily e-paper made from them.
//
// It is separate from the Bangla portal on purpose: its own tables, its own
// templates (web/en) and its own routes (/en, /epaper). The Bangla portal's
// code, templates and data are not touched.
package english

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Article is one English story.
type Article struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey"`
	Title       string    `gorm:"size:500"`
	Summary     string    `gorm:"type:text"`
	Content     string    `gorm:"type:text"` // the story in our words, as <p> paragraphs; empty for a brief
	ImageURL    string    `gorm:"size:1000"`
	SourceName  string    `gorm:"size:100"`
	SourceURL   string    `gorm:"size:1000;uniqueIndex"`
	Section     string    `gorm:"size:40;index"`
	Sub         string    `gorm:"size:60;index"`
	Rewritten   bool
	RewrittenAt *time.Time // when the AI wrote it, for the day's cap
	PublishedAt time.Time  `gorm:"index"`
	CreatedAt   time.Time

	// A Daily Star story's own credits, as its site has them (DSStory.article;
	// never stored here): the byline, the kicker, the photo's caption, and the
	// date of a story older than the edition's day.
	Byline       string `gorm:"-" json:"-"`
	Kicker       string `gorm:"-" json:"-"`
	PhotoCaption string `gorm:"-" json:"-"`
	Dated        string `gorm:"-" json:"-"`
	FromDS       bool   `gorm:"-" json:"-"` // one of the Daily Star edition's stories
}

func (Article) TableName() string { return "en_articles" }

// BeforeCreate gives a story an id.
func (a *Article) BeforeCreate(*gorm.DB) error {
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	return nil
}

// AfterFind drops the "Details" link text Dhaka Tribune's feed ends its
// summaries with, from stories stored before the reader dropped it, and the
// backslash a rewrite now and then left before a quote mark (\"She said).
func (a *Article) AfterFind(*gorm.DB) error {
	a.Summary = strings.TrimSuffix(a.Summary, " Details")
	a.Title, a.Summary, a.Content = unslash(a.Title), unslash(a.Summary), unslash(a.Content)
	return nil
}

// strayBackslash: a backslash before a quote mark, as text or as an HTML
// entity, that a twice-escaped AI answer leaves in the story.
var strayBackslash = strings.NewReplacer(`\&#34;`, `&#34;`, `\&#39;`, `&#39;`, `\&quot;`, `&quot;`, `\"`, `"`, `\'`, `'`)

func unslash(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	return strayBackslash.Replace(s)
}

// Brief reports whether only a summary may be shown (the story could not be
// rewritten), so the page links to the full story at its source.
func (a Article) Brief() bool { return a.Content == "" }

// Seen records a source address already looked at, so a story that could not
// be used is not fetched again on every run.
type Seen struct {
	URL       string `gorm:"primaryKey;size:1000"`
	CreatedAt time.Time
}

func (Seen) TableName() string { return "en_seen" }

// Edition is one day's e-paper: the stories on each page, in order.
type Edition struct {
	Date      string `gorm:"primaryKey;size:10"` // 2006-01-02, Dhaka time
	Pages     string `gorm:"type:text"`          // JSON []EditionPage
	Layout    int    // the layout rules it was made with (editionLayout)
	CreatedAt time.Time
}

func (Edition) TableName() string { return "en_editions" }

// EpaperRead counts how often a story of a day's e-paper was opened, for the
// e-paper's "Most Popular Article" list.
type EpaperRead struct {
	Date      string `gorm:"primaryKey;size:10"`
	ArticleID string `gorm:"primaryKey;size:36"`
	Count     int
}

func (EpaperRead) TableName() string { return "en_epaper_reads" }

// EditionPage is one printed page of an edition.
type EditionPage struct {
	No      int      `json:"no"`
	Name    string   `json:"name"`
	Group   string   `json:"group,omitempty"`  // a supplement (Business, Lifestyle); "" is the Dhaka Edition
	Layout  string   `json:"layout,omitempty"` // the Star's page it is set like (layoutKey)
	Stories []string `json:"stories"`          // article ids, the lead first
	// The Daily Star edition's (dsedition.go): the title its folio prints
	// when it is set like a page of another title, the desk whose stories it
	// prints, a continuation page (the rest of stories begun earlier), a
	// page of a desk's older stories (nothing new that day).
	Title string `json:"title,omitempty"`
	Desk  string `json:"desk,omitempty"`
	Cont  bool   `json:"cont,omitempty"`
	Older bool   `json:"older,omitempty"`
	// Fillers are a desk's older stories, dated, that the continuation pages
	// may print whole after everything of the day, should they have room
	// left (epaper.js prints only those that fit, so no page ends half empty).
	Fillers []string `json:"fillers,omitempty"`
}
