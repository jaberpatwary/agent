package english

import (
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm/clause"
)

// A signed-in reader's own pages, as The Daily Star's e-paper has them
// behind the reader's name at the end of its tool bar (the panel from the
// right: Change Password, My Profile, My Favourite Articles, Logout), and
// "Save as favourite" in the Text View.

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
const maxFavourites = 1000

// signedIn is the reader signed in; else the browser is sent to sign in,
// and back to this page after.
func (s *site) signedIn(c *gin.Context, back string) *Reader {
	r := s.acc.reader(c)
	if r == nil {
		c.Redirect(http.StatusFound, "/epaper/login?next="+back)
	}
	return r
}

// cutRunes is s at most n characters long.
func cutRunes(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

// --- My Profile -----------------------------------------------------------------

// subRow is a subscription as the profile lists it.
type subRow struct {
	Plan     string
	Amount   int
	From, To time.Time
	Now      bool // it runs today
}

func (s *site) profileData(r *Reader, form map[string]string) map[string]any {
	var subs []Subscription
	s.db.Where("reader_id = ?", r.ID).Order("starts desc").Limit(50).Find(&subs)
	now := time.Now()
	rows := make([]subRow, 0, len(subs))
	for _, sb := range subs {
		name := "Staff access"
		if p, ok := planByID(sb.Plan); ok {
			name = p.Name
		}
		rows = append(rows, subRow{Plan: name, Amount: sb.Amount, From: sb.Starts.In(dhaka), To: sb.Ends.In(dhaka),
			Now: !sb.Starts.After(now) && sb.Ends.After(now)})
	}
	var ways []string
	if r.Password != "" {
		ways = append(ways, "Email and password")
	}
	if r.Google != "" {
		ways = append(ways, "Google")
	}
	if r.Facebook != "" {
		ways = append(ways, "Facebook")
	}
	var favs int64
	s.db.Model(&Favourite{}).Where("reader_id = ?", r.ID).Count(&favs)
	if form == nil {
		form = map[string]string{"Name": r.Name, "Phone": r.Phone}
	}
	return map[string]any{"Form": form, "Subs": rows, "Ways": ways, "FavCount": favs, "Since": r.CreatedAt.In(dhaka)}
}

// profilePage is My Profile: who the reader is, their subscriptions, and
// their name and mobile number to change.
func (s *site) profilePage(c *gin.Context) {
	r := s.signedIn(c, "/epaper/profile")
	if r == nil {
		return
	}
	s.accountPage(c, http.StatusOK, "en_ep_profile.html", s.profileData(r, nil))
}

func (s *site) profilePost(c *gin.Context) {
	a := s.acc
	r := s.signedIn(c, "/epaper/profile")
	if r == nil {
		return
	}
	f := map[string]string{"Name": strings.TrimSpace(c.PostForm("name")), "Phone": strings.TrimSpace(c.PostForm("phone"))}
	again := func(code int, e string) {
		d := s.profileData(r, f)
		d["Err"] = accountErrors[e]
		s.accountPage(c, code, "en_ep_profile.html", d)
	}
	switch {
	case !a.csrfOK(c):
		again(http.StatusForbidden, "expired")
		return
	case f["Name"] == "" || utf8.RuneCountInString(f["Name"]) > 120:
		again(http.StatusBadRequest, "name")
		return
	case f["Phone"] != "" && !phoneRe.MatchString(f["Phone"]):
		again(http.StatusBadRequest, "phone")
		return
	}
	if err := a.db.Model(&Reader{}).Where("id = ?", r.ID).Updates(map[string]any{"name": f["Name"], "phone": f["Phone"]}).Error; err != nil {
		again(http.StatusInternalServerError, "not-saved")
		return
	}
	c.Redirect(http.StatusFound, "/epaper/profile?m=profile-saved")
}

// --- Change Password ------------------------------------------------------------

// passwordPage is Change Password: the present one, then the new one
// twice. An account made through Google or Facebook has none yet: it sets
// one, to sign in with its email too.
func (s *site) passwordPage(c *gin.Context) {
	r := s.signedIn(c, "/epaper/password")
	if r == nil {
		return
	}
	s.accountPage(c, http.StatusOK, "en_ep_password.html", map[string]any{"HasPassword": r.Password != ""})
}

func (s *site) passwordPost(c *gin.Context) {
	a := s.acc
	r := s.signedIn(c, "/epaper/password")
	if r == nil {
		return
	}
	again := func(code int, e string) {
		s.accountPage(c, code, "en_ep_password.html", map[string]any{"HasPassword": r.Password != "", "Err": accountErrors[e]})
	}
	if !a.csrfOK(c) {
		again(http.StatusForbidden, "expired")
		return
	}
	key := "pw:" + r.ID.String()
	if !a.tries.allow(key, 8, 15*time.Minute) {
		again(http.StatusTooManyRequests, "too-many")
		return
	}
	if r.Password != "" && bcrypt.CompareHashAndPassword([]byte(r.Password), []byte(c.PostForm("current"))) != nil {
		a.tries.hit(key)
		again(http.StatusUnauthorized, "bad-current")
		return
	}
	if p := passwordProblem(c.PostForm("password"), c.PostForm("password2")); p != "" {
		again(http.StatusBadRequest, p)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(c.PostForm("password")), 12)
	if err != nil {
		again(http.StatusInternalServerError, "not-saved")
		return
	}
	remember := a.remembered(c)
	if err := a.db.Model(&Reader{}).Where("id = ?", r.ID).Update("password", string(hash)).Error; err != nil {
		again(http.StatusInternalServerError, "not-saved")
		return
	}
	a.tries.reset(key)
	a.db.Where("reader_id = ?", r.ID).Delete(&ReaderSession{}) // signed out on every other browser
	r.Password = string(hash)
	a.signIn(c, *r, remember) // and signed in again on this one
	c.Redirect(http.StatusFound, "/epaper/profile?m=password-saved")
}

// remembered tells this browser signed in with "Remember Me" (its sign-in
// runs for longer than a day).
func (a *accounts) remembered(c *gin.Context) bool {
	tok, err := c.Cookie(sessionCookie)
	if err != nil || len(tok) != 64 {
		return false
	}
	var ss ReaderSession
	return a.db.Where("hash = ?", hashToken(tok)).First(&ss).Error == nil && time.Until(ss.Expires) > sessionFor+time.Hour
}

// --- My Favourite Articles ------------------------------------------------------

// storyPage is the page of an edition a story begins on: its number, and
// its name as the page list gives it.
func storyPage(pages []EditionPage, id string) (int, string, bool) {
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
				label := fmt.Sprintf("%d: %s", gno, strings.ToUpper(pageName(p.Name)))
				if p.Group != "" {
					label = p.Group + " " + label
				}
				return p.No, label, true
			}
		}
	}
	return 0, "", false
}

// favIDs are those of a reader's favourites among some stories (an
// edition's: the Text View's heart is filled for them).
func (s *site) favIDs(r *Reader, ids []string) []string {
	out := []string{}
	if r != nil && len(ids) > 0 {
		s.db.Model(&Favourite{}).Where("reader_id = ? AND story_id IN ?", r.ID, ids).Pluck("story_id", &out)
	}
	return out
}

// favPost saves a story of an edition as the reader's favourite ("Save as
// favourite" in the Text View), or takes it off (on=0; also Remove on the
// list, whose form comes back to the list: back=1). The viewer is answered
// {"saved": true|false}.
func (s *site) favPost(c *gin.Context) {
	a := s.acc
	r := a.reader(c)
	back := c.PostForm("back") != ""
	fail := func(code int, e string) {
		if back {
			c.Redirect(http.StatusFound, "/epaper/favourites?e="+e)
			return
		}
		c.JSON(code, gin.H{"error": e})
	}
	id := c.Param("id")
	switch {
	case r == nil:
		if back {
			c.Redirect(http.StatusFound, "/epaper/login?next=/epaper/favourites")
			return
		}
		c.JSON(http.StatusUnauthorized, gin.H{"error": "sign in"})
		return
	case !a.csrfOK(c):
		fail(http.StatusForbidden, "expired")
		return
	}
	u, err := uuid.Parse(id)
	if err != nil {
		fail(http.StatusBadRequest, "not-saved")
		return
	}
	id = u.String()
	if c.PostForm("on") == "0" {
		a.db.Where("reader_id = ? AND story_id = ?", r.ID, id).Delete(&Favourite{})
		if back {
			c.Redirect(http.StatusFound, "/epaper/favourites?m=fav-removed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"saved": false})
		return
	}
	date := c.PostForm("date")
	ed, pages, err := editionFor(s.editions(), date)
	if err != nil || ed.Date != date {
		fail(http.StatusNotFound, "not-saved")
		return
	}
	no, label, ok := storyPage(pages, id)
	st, found := s.storiesOf([]string{id}, date)[id]
	if !ok || !found {
		fail(http.StatusNotFound, "not-saved")
		return
	}
	var n int64
	a.db.Model(&Favourite{}).Where("reader_id = ? AND story_id <> ?", r.ID, id).Count(&n)
	if n >= maxFavourites {
		c.JSON(http.StatusConflict, gin.H{"error": "full"})
		return
	}
	img := st.ImageURL
	if len(img) > 1000 {
		img = ""
	}
	f := Favourite{ReaderID: r.ID, StoryID: id, Date: date, Page: no, PageName: cutRunes(label, 120), Title: cutRunes(st.Title, 400), Image: img}
	err = a.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "reader_id"}, {Name: "story_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"date", "page", "page_name", "title", "image"}),
	}).Create(&f).Error
	if err != nil {
		fail(http.StatusInternalServerError, "not-saved")
		return
	}
	c.JSON(http.StatusOK, gin.H{"saved": true})
}

// favItem is a favourite as the list shows it.
type favItem struct {
	Favourite
	URL, Thumb, Day string
}

// favouritesPage is My Favourite Articles: the stories the reader saved,
// the last first, each opening on its page of its edition.
func (s *site) favouritesPage(c *gin.Context) {
	r := s.signedIn(c, "/epaper/favourites")
	if r == nil {
		return
	}
	var favs []Favourite
	s.db.Where("reader_id = ?", r.ID).Order("created_at desc").Limit(maxFavourites).Find(&favs)
	items := make([]favItem, 0, len(favs))
	for _, f := range favs {
		day, _ := time.Parse("2006-01-02", f.Date)
		it := favItem{Favourite: f, URL: epaperURL(f.Date, f.Page, 2) + "&aid=" + f.StoryID, Day: day.Format("2 January 2006")}
		if f.Image != "" {
			it.Thumb = epImg(f.Image, 300)
		}
		items = append(items, it)
	}
	s.accountPage(c, http.StatusOK, "en_ep_favourites.html", map[string]any{"Favs": items})
}
