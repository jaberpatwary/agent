// Package handler is the e-paper's web side: its routes under /epaper, its
// pages drawn from epaper/frontend/templates, its files served from
// epaper/frontend/static, the readers' cookies and forms. What it shows
// comes from the usecases.
package handler

import (
	"context"
	"fmt"
	"html/template"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	endomain "bangla-news-aggregator/english/backend/domain"
	"bangla-news-aggregator/epaper/backend/domain"
	"bangla-news-aggregator/epaper/backend/gateway"
	"bangla-news-aggregator/epaper/backend/usecase"
)

// Where the e-paper's pages and files are kept, from the project folder
// (the server runs there; the Docker image keeps the same layout).
var (
	TemplateDir = "epaper/frontend/templates"
	StaticDir   = "epaper/frontend/static"
)

type site struct {
	viewer   *usecase.Viewer
	accounts *usecase.Accounts
	images   *gateway.EPImages
	tpl      *template.Template
}

// Mount adds the e-paper (/epaper), its readers' panel and its files
// (/epaper/static).
func Mount(r *gin.Engine, viewer *usecase.Viewer, accounts *usecase.Accounts, images *gateway.EPImages) error {
	tpl, err := template.New("").Funcs(funcs()).ParseGlob(TemplateDir + "/*.html")
	if err != nil {
		return fmt.Errorf("epaper: templates: %w", err)
	}
	s := &site{viewer: viewer, accounts: accounts, images: images, tpl: tpl}
	r.Static("/epaper/static", StaticDir)
	r.GET("/epaper", s.epaperHome)
	r.GET("/epaper/", s.epaperHome)
	r.GET("/epaper/DhakaEdition", s.epaper)
	r.GET("/epaper/faq", s.epaperFAQ)
	r.GET("/epaper/popular", s.epaperPopular)
	r.GET("/epaper/export", s.epaperExport)
	r.POST("/epaper/read/:id", s.epaperRead)
	// The readers' panel (accounts.go).
	r.GET("/epaper/login", s.signInPage)
	r.POST("/epaper/login", s.signInPost)
	r.POST("/epaper/logout", s.signOutPost)
	r.GET("/epaper/register", s.signUpPage)
	r.POST("/epaper/register", s.signUpPost)
	r.GET("/epaper/forgot", s.forgotPage)
	r.POST("/epaper/forgot", s.forgotPost)
	r.GET("/epaper/reset", s.resetPage)
	r.POST("/epaper/reset", s.resetPost)
	r.GET("/epaper/subscribe", s.subscribePage)
	r.POST("/epaper/subscribe", s.subscribePost)
	r.GET("/epaper/auth/:provider", s.oauthStart)
	r.GET("/epaper/auth/:provider/callback", s.oauthCallback)
	// A signed-in reader's own pages (readerpages.go).
	r.GET("/epaper/profile", s.profilePage)
	r.POST("/epaper/profile", s.profilePost)
	r.GET("/epaper/password", s.passwordPage)
	r.POST("/epaper/password", s.passwordPost)
	r.GET("/epaper/favourites", s.favouritesPage)
	r.POST("/epaper/fav/:id", s.favPost)
	r.GET("/epaper/editor", s.editorNotes) // the AI night editor's notes, this computer only
	r.GET("/epaper/img", s.images.Serve)   // the e-paper's photos, made smaller
	return nil
}

func (s *site) render(c *gin.Context, code int, name string, data map[string]any) {
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.Status(code)
	if err := s.tpl.ExecuteTemplate(c.Writer, name, data); err != nil {
		log.Printf("[epaper] %s: %v", name, err)
	}
}

func (s *site) notFound(c *gin.Context) {
	s.render(c, http.StatusNotFound, "ep_error.html", map[string]any{})
}

// epaperURL is the address of an edition's page, as The Daily Star's
// e-paper has it (view 2: the page with the story beside it).
func epaperURL(date string, page, view int) string {
	t, _ := time.Parse("2006-01-02", date)
	return fmt.Sprintf("/epaper/DhakaEdition?eid=1&edate=%s&pgid=%d&view=%d", url.QueryEscape(t.Format("02/01/2006")), page, view)
}

func (s *site) epaperHome(c *gin.Context) {
	if !s.allowed(c, true) {
		return
	}
	ed, _, err := s.viewer.For("")
	if err != nil {
		s.render(c, http.StatusOK, "en_epaper.html", s.withReader(c, map[string]any{"NoEdition": true, "View": 1, "Page": 1}))
		return
	}
	c.Redirect(http.StatusFound, epaperURL(ed.Date, 1, 2))
}

// withReader adds the reader signed in (and the form token, to sign out)
// to an e-paper page's data.
func (s *site) withReader(c *gin.Context, data map[string]any) map[string]any {
	if r := s.reader(c); r != nil {
		data["Reader"], data["Token"] = r, s.csrf(c)
		if u := s.accounts.PaidUntil(r); !u.IsZero() {
			data["Until"] = u.In(endomain.Dhaka)
		}
	}
	return data
}

func (s *site) epaper(c *gin.Context) {
	if !s.allowed(c, true) {
		return
	}
	date := ""
	if t, err := time.Parse("02/01/2006", c.Query("edate")); err == nil {
		date = t.Format("2006-01-02")
	}
	ed, pages, err := s.viewer.For(date)
	if err != nil {
		s.render(c, http.StatusOK, "en_epaper.html", s.withReader(c, map[string]any{"NoEdition": true, "View": 1, "Page": 1}))
		return
	}
	if date != "" && ed.Date != date {
		c.Redirect(http.StatusFound, epaperURL(ed.Date, 1, 2))
		return
	}
	pg, _ := strconv.Atoi(c.DefaultQuery("pgid", "1"))
	if pg < 1 || pg > len(pages) {
		pg = 1
	}
	view, _ := strconv.Atoi(c.DefaultQuery("view", "2"))
	if view != 1 {
		view = 2 // the page with the story clip beside it, as The Daily Star opens
	}
	// Every story on every page, for the page drawings and the pop-ups.
	drawn, groups, main, ids := s.viewer.Draw(ed.Date, pages)
	dates := s.viewer.Dates(366)
	day, _ := time.ParseInLocation("2006-01-02", ed.Date, endomain.Dhaka)
	s.render(c, http.StatusOK, "en_epaper.html", s.withReader(c, map[string]any{
		"Date": ed.Date, "Day": day, "Pages": drawn, "Groups": groups, "Page": pg, "View": view, "Dates": dates,
		"PrevDate": domain.Neighbour(dates, ed.Date, 1), "NextDate": domain.Neighbour(dates, ed.Date, -1),
		"MinDate": domain.Last(dates), "MaxDate": domain.First(dates), "AID": c.Query("aid"),
		"Ticker": s.viewer.Ticker(), "BanglaDate": domain.BanglaDate(day), "PageCount": main,
		"InDesign": onThisComputer(c.Request), "DS": s.viewer.DS(), "Favs": s.accounts.FavouriteIDs(s.reader(c), ids),
	}))
}

// onThisComputer tells whether the page was asked for by a browser on the
// computer the portal runs on (http://localhost:8082, http://127.0.0.1:8082).
// Only there does the e-paper have its Id button: the InDesign bridge that
// button talks to runs on that computer (epaper/indd-bridge), and the hosted
// site leaves it out. On Render (which sets RENDER=true) it is never shown,
// whatever Host its proxy passes on.
func onThisComputer(r *http.Request) bool {
	if os.Getenv("RENDER") != "" {
		return false
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// epaperRead counts one opening of an e-paper story (the reader's browser
// sends it when a story is opened), for "Most Popular Article".
func (s *site) epaperRead(c *gin.Context) {
	if !s.allowed(c, false) {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	date := c.Query("date")
	if _, derr := time.Parse("2006-01-02", date); err != nil || derr != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	if err := s.viewer.CountRead(date, id.String()); err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	c.Status(http.StatusNoContent)
}

// epaperPopular lists a day's most opened e-paper stories (then the order
// they were printed in, while few have been read).
func (s *site) epaperPopular(c *gin.Context) {
	if !s.allowed(c, false) {
		return
	}
	if !s.viewer.DS() && s.popularFromMirror(c) { // a copy shows the hosted site's list
		return
	}
	c.JSON(http.StatusOK, s.viewer.Popular(c.Query("date")))
}

// popularFromMirror hands on the hosted site's "Most Popular Article", so a
// copy shows the same list; false when this is no copy or it cannot be had.
func (s *site) popularFromMirror(c *gin.Context) bool {
	base := s.viewer.MirrorBase()
	if base == "" {
		return false
	}
	u := base + "/epaper/popular"
	if d := c.Query("date"); d != "" {
		u += "?date=" + url.QueryEscape(d)
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return false
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil || res.StatusCode != http.StatusOK {
		return false
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", body)
	return true
}

// epaperExport hands out an edition (the latest, or the one of ?date=) with
// every story on its pages and the page plans they are set on.
func (s *site) epaperExport(c *gin.Context) {
	out, err := s.viewer.Export(c.Query("date"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "no edition"})
		return
	}
	c.Header("Cache-Control", "public, max-age=120")
	c.JSON(http.StatusOK, out)
}

// epaperFAQ answers readers' questions about the e-paper.
func (s *site) epaperFAQ(c *gin.Context) {
	s.render(c, http.StatusOK, "en_epaper_faq.html", map[string]any{})
}

// editorNotes is the AI editor's work on an edition, on this computer
// only (/epaper/editor?date=2026-11-28; the latest without a date): the
// stories it put on other desks, the front and back pages it chose, the
// problems it found.
func (s *site) editorNotes(c *gin.Context) {
	if !s.viewer.DS() || !onThisComputer(c.Request) {
		s.notFound(c)
		return
	}
	n := s.viewer.Notes(c.Query("date"))
	data := map[string]any{"Dates": n.Dates}
	if n.Found {
		data["Note"], data["Front"], data["Back"], data["Moved"], data["Issues"] = n.Note, n.Front, n.Back, n.Moved, n.Issues
	}
	s.accountPage(c, http.StatusOK, "en_ep_editor.html", data)
}
