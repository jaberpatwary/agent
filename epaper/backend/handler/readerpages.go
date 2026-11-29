package handler

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	endomain "bangla-news-aggregator/english/backend/domain"
	"bangla-news-aggregator/epaper/backend/domain"
	"bangla-news-aggregator/epaper/backend/usecase"
)

// A signed-in reader's own pages, as The Daily Star's e-paper has them
// behind the reader's name at the end of its tool bar (the panel from the
// right: Change Password, My Profile, My Favourite Articles, Logout), and
// "Save as favourite" in the Text View.

// signedIn is the reader signed in; else the browser is sent to sign in,
// and back to this page after.
func (s *site) signedIn(c *gin.Context, back string) *domain.Reader {
	r := s.reader(c)
	if r == nil {
		c.Redirect(http.StatusFound, "/epaper/login?next="+back)
	}
	return r
}

// subRow is a subscription as the profile lists it.
type subRow struct {
	Plan     string
	Amount   int
	From, To time.Time
	Now      bool // it runs today
}

func (s *site) profileData(r *domain.Reader, form map[string]string) map[string]any {
	now := time.Now()
	subs := s.accounts.Subscriptions(r)
	rows := make([]subRow, 0, len(subs))
	for _, sb := range subs {
		name := "Staff access"
		if p, ok := domain.PlanByID(sb.Plan); ok {
			name = p.Name
		}
		rows = append(rows, subRow{Plan: name, Amount: sb.Amount, From: sb.Starts.In(endomain.Dhaka), To: sb.Ends.In(endomain.Dhaka),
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
	if form == nil {
		form = map[string]string{"Name": r.Name, "Phone": r.Phone}
	}
	return map[string]any{"Form": form, "Subs": rows, "Ways": ways, "FavCount": s.accounts.CountFavourites(r), "Since": r.CreatedAt.In(endomain.Dhaka)}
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
	if !csrfOK(c) {
		again(http.StatusForbidden, "expired")
		return
	}
	if err := s.accounts.SetProfile(r, f["Name"], f["Phone"]); err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, usecase.ErrNotSaved) {
			code = http.StatusInternalServerError
		}
		again(code, problem(err))
		return
	}
	c.Redirect(http.StatusFound, "/epaper/profile?m=profile-saved")
}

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
	r := s.signedIn(c, "/epaper/password")
	if r == nil {
		return
	}
	hadPassword := r.Password != ""
	again := func(code int, e string) {
		s.accountPage(c, code, "en_ep_password.html", map[string]any{"HasPassword": hadPassword, "Err": accountErrors[e]})
	}
	if !csrfOK(c) {
		again(http.StatusForbidden, "expired")
		return
	}
	tok, _ := c.Cookie(sessionCookie)
	remember := s.accounts.Remembered(tok)
	if err := s.accounts.ChangePassword(r, c.PostForm("current"), c.PostForm("password"), c.PostForm("password2")); err != nil {
		code := http.StatusBadRequest
		switch {
		case errors.Is(err, usecase.ErrTooMany):
			code = http.StatusTooManyRequests
		case errors.Is(err, usecase.ErrBadCurrent):
			code = http.StatusUnauthorized
		case errors.Is(err, usecase.ErrNotSaved):
			code = http.StatusInternalServerError
		}
		again(code, problem(err))
		return
	}
	s.signIn(c, *r, remember) // signed out on every other browser, in again on this one
	c.Redirect(http.StatusFound, "/epaper/profile?m=password-saved")
}

// favPost saves a story of an edition as the reader's favourite ("Save as
// favourite" in the Text View), or takes it off (on=0; also Remove on the
// list, whose form comes back to the list: back=1). The viewer is answered
// {"saved": true|false}.
func (s *site) favPost(c *gin.Context) {
	r := s.reader(c)
	back := c.PostForm("back") != ""
	fail := func(code int, e string) {
		if back {
			c.Redirect(http.StatusFound, "/epaper/favourites?e="+e)
			return
		}
		c.JSON(code, gin.H{"error": e})
	}
	switch {
	case r == nil:
		if back {
			c.Redirect(http.StatusFound, "/epaper/login?next=/epaper/favourites")
			return
		}
		c.JSON(http.StatusUnauthorized, gin.H{"error": "sign in"})
		return
	case !csrfOK(c):
		fail(http.StatusForbidden, "expired")
		return
	}
	u, err := uuid.Parse(c.Param("id"))
	if err != nil {
		fail(http.StatusBadRequest, "not-saved")
		return
	}
	id := u.String()
	if c.PostForm("on") == "0" {
		s.accounts.RemoveFavourite(r, id)
		if back {
			c.Redirect(http.StatusFound, "/epaper/favourites?m=fav-removed")
			return
		}
		c.JSON(http.StatusOK, gin.H{"saved": false})
		return
	}
	date := c.PostForm("date")
	st, err := s.viewer.Story(date, id)
	if err != nil {
		fail(http.StatusNotFound, "not-saved")
		return
	}
	err = s.accounts.SaveFavourite(r, domain.Favourite{StoryID: id, Date: date, Page: st.Page, PageName: st.PageName, Title: st.Title, Image: st.Image})
	if errors.Is(err, usecase.ErrFull) {
		c.JSON(http.StatusConflict, gin.H{"error": "full"})
		return
	}
	if err != nil {
		fail(http.StatusInternalServerError, "not-saved")
		return
	}
	c.JSON(http.StatusOK, gin.H{"saved": true})
}

// favItem is a favourite as the list shows it.
type favItem struct {
	domain.Favourite
	URL, Thumb, Day string
}

// favouritesPage is My Favourite Articles: the stories the reader saved,
// the last first, each opening on its page of its edition.
func (s *site) favouritesPage(c *gin.Context) {
	r := s.signedIn(c, "/epaper/favourites")
	if r == nil {
		return
	}
	favs := s.accounts.Favourites(r)
	items := make([]favItem, 0, len(favs))
	for _, f := range favs {
		day, _ := time.Parse("2006-01-02", f.Date)
		it := favItem{Favourite: f, URL: epaperURL(f.Date, f.Page, 2) + "&aid=" + f.StoryID, Day: day.Format("2 January 2006")}
		if f.Image != "" {
			it.Thumb = domain.EPImg(f.Image, 300)
		}
		items = append(items, it)
	}
	s.accountPage(c, http.StatusOK, "en_ep_favourites.html", map[string]any{"Favs": items})
}
