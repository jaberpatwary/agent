package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// placeholderImage reports an outlet's stand-in picture (its logo, shown
// when a story has no photo of its own).
func PlaceholderImage(u string) bool {
	l := strings.ToLower(u)
	return strings.Contains(l, "logo") || strings.Contains(l, "default-image") || strings.Contains(l, "placeholder") ||
		strings.Contains(l, "no-img") || strings.Contains(l, "no_img") || strings.Contains(l, "no-image")
}

// advertorial reports paid content an outlet's feed carries among its news
// ("Promotional Content: …"); the portal shows no advertising.
func Advertorial(title string) bool {
	l := strings.ToLower(title)
	for _, p := range []string{"promotional content", "sponsored", "advertorial", "press release"} {
		if strings.HasPrefix(l, p) {
			return true
		}
	}
	return false
}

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
	a.Title, a.Summary, a.Content = Unslash(a.Title), Unslash(a.Summary), Unslash(a.Content)
	return nil
}

// strayBackslash: a backslash before a quote mark, as text or as an HTML
// entity, that a twice-escaped AI answer leaves in the story.
var strayBackslash = strings.NewReplacer(`\&#34;`, `&#34;`, `\&#39;`, `&#39;`, `\&quot;`, `&quot;`, `\"`, `"`, `\'`, `'`)

func Unslash(s string) string {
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
