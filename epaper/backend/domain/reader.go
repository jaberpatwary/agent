package domain

import (
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Favourite is a story a reader saved, with what their list shows of it: so
// the list stays whole when the story is read again or its edition goes.
type Favourite struct {
	ReaderID  uuid.UUID `gorm:"type:uuid;primaryKey"`
	StoryID   string    `gorm:"size:64;primaryKey"`
	Date      string    `gorm:"size:10"` // the edition, 2006-01-02
	Page      int       // the page it begins on
	PageName  string    `gorm:"size:120"` // as the page list names it: "3: CITY", "Business 2: MARKETS"
	Title     string    `gorm:"size:500"`
	Image     string    `gorm:"size:1000"`
	CreatedAt time.Time `gorm:"index"`
}

func (Favourite) TableName() string { return "en_reader_favs" }

// maxFavourites is the most a reader keeps (a story more is refused).
const MaxFavourites = 1000

// storyPage is the page of an edition a story begins on: its number, and
// its name as the page list gives it.
func StoryPage(pages []EditionPage, id string) (int, string, bool) {
	g, gno := "-", 0
	for _, p := range pages {
		if p.Group != g {
			g, gno = p.Group, 0
		}
		gno++
		for _, list := range [][]string{p.Stories, p.Fillers} {
			for _, sid := range list {
				if sid != id {
					continue
				}
				label := fmt.Sprintf("%d: %s", gno, strings.ToUpper(PageName(p.Name)))
				if p.Group != "" {
					label = p.Group + " " + label
				}
				return p.No, label, true
			}
		}
	}
	return 0, "", false
}

// Reader is a reader's account.
type Reader struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	Email     string    `gorm:"size:200;uniqueIndex"`
	Name      string    `gorm:"size:200"`
	Phone     string    `gorm:"size:40"`
	Password  string    `gorm:"size:100"` // bcrypt; "" for an account made through Google or Facebook
	Google    string    `gorm:"size:100;index"`
	Facebook  string    `gorm:"size:100;index"`
	CreatedAt time.Time
}

func (Reader) TableName() string { return "en_readers" }

// ReaderSession is a reader signed in on one browser; the browser keeps the
// token, this its hash.
type ReaderSession struct {
	Hash      string    `gorm:"size:64;primaryKey"`
	ReaderID  uuid.UUID `gorm:"type:uuid;index"`
	Expires   time.Time `gorm:"index"`
	CreatedAt time.Time
}

func (ReaderSession) TableName() string { return "en_reader_sessions" }

// Subscription is a plan a reader took, the days it runs.
type Subscription struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	ReaderID  uuid.UUID `gorm:"type:uuid;index"`
	Plan      int
	Amount    int // taka
	Starts    time.Time
	Ends      time.Time `gorm:"index"`
	PaidVia   string    `gorm:"size:40"` // "test": taken on this copy without a payment
	CreatedAt time.Time
}

func (Subscription) TableName() string { return "en_subscriptions" }

// ResetToken is a link to set a forgotten password again (its hash).
type ResetToken struct {
	Hash      string    `gorm:"size:64;primaryKey"`
	ReaderID  uuid.UUID `gorm:"type:uuid;index"`
	Expires   time.Time
	Used      bool
	CreatedAt time.Time
}

func (ResetToken) TableName() string { return "en_reset_tokens" }

// ReaderPlan is a subscription plan; its number is the Star's
// (profile.thedailystar.net/subscribe?plan=5).
type ReaderPlan struct {
	ID   int
	Name string
	Taka int
	Days int
}

var ReaderPlans = []ReaderPlan{
	{1, "1 Month Access", 150, 30},
	{5, "3 Months Access", 350, 90},
	{9, "6 Months Access", 600, 180},
	{13, "1 Year Access", 800, 365},
}

func PlanByID(id int) (ReaderPlan, bool) {
	for _, p := range ReaderPlans {
		if p.ID == id {
			return p, true
		}
	}
	return ReaderPlan{}, false
}

func NormEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

func ValidEmail(e string) bool {
	if len(e) < 6 || len(e) > 200 || strings.ContainsAny(e, " <>,;\"") {
		return false
	}
	at, err := mail.ParseAddress(e)
	return err == nil && at.Address == e && strings.Contains(e[strings.LastIndex(e, "@"):], ".")
}

var PhoneRe = regexp.MustCompile(`^\+?[0-9][0-9 -]{5,18}[0-9]$`)

// passwordProblem says what is wrong with a new password ("" if nothing).
func PasswordProblem(p, again string) string {
	switch {
	case utf8.RuneCountInString(p) < 8:
		return "short"
	case len(p) > 72:
		return "long"
	case p != again:
		return "mismatch"
	}
	return ""
}

func PlanOf(s string) *ReaderPlan {
	if p, ok := PlanByID(Atoi(s)); ok {
		return &p
	}
	return nil
}
