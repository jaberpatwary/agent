// Package handler is the English portal's web side: its routes under /en,
// its pages drawn from english/frontend/templates and its files served from
// english/frontend/static.
package handler

import (
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"bangla-news-aggregator/english/backend/domain"
	"bangla-news-aggregator/english/backend/usecase"
)

// Where the English portal's pages and files are kept, from the project
// folder (the server runs there; the Docker image keeps the same layout).
var (
	TemplateDir = "english/frontend/templates"
	StaticDir   = "english/frontend/static"
)

type site struct {
	portal *usecase.Portal
	tpl    *template.Template
}

// Mount adds the English portal's pages (/en) and files (/en/static).
func Mount(r *gin.Engine, portal *usecase.Portal) error {
	tpl, err := template.New("").Funcs(funcs()).ParseGlob(TemplateDir + "/*.html")
	if err != nil {
		return fmt.Errorf("english: templates: %w", err)
	}
	s := &site{portal: portal, tpl: tpl}
	r.Static("/en/static", StaticDir)
	r.GET("/en", s.home)
	r.GET("/en/", s.home)
	r.GET("/en/todays-news", s.todays)
	r.GET("/en/search", s.search)
	r.GET("/en/article/:id", s.article)
	r.GET("/en/:section", s.section)
	r.GET("/en/:section/:sub", s.section)
	r.GET("/en/:section/:sub/:sub2", s.section)
	return nil
}

func (s *site) render(c *gin.Context, code int, name string, data map[string]any) {
	data["HeaderNews"] = s.portal.Latest(3)
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.Status(code)
	if err := s.tpl.ExecuteTemplate(c.Writer, name, data); err != nil {
		log.Printf("[en] %s: %v", name, err)
	}
}

func (s *site) notFound(c *gin.Context) {
	s.render(c, http.StatusNotFound, "en_error.html", map[string]any{})
}

func pageOf(c *gin.Context) int {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	return page
}

func (s *site) home(c *gin.Context) {
	blocks := s.portal.Home()
	if blocks == nil {
		s.render(c, http.StatusOK, "en_section.html", map[string]any{"Title": "News", "Empty": true})
		return
	}
	s.render(c, http.StatusOK, "en_home.html", map[string]any{"Blocks": blocks, "Canonical": "/en/"})
}

func (s *site) section(c *gin.Context) {
	sec, ok := domain.FindSection(c.Param("section"))
	if !ok {
		s.notFound(c)
		return
	}
	subKey := c.Param("sub")
	if v := c.Param("sub2"); v != "" {
		subKey = v
	}
	var sub domain.Sub
	if subKey != "" {
		if sub, ok = domain.FindSub(sec, subKey); !ok {
			s.notFound(c)
			return
		}
	}
	page := pageOf(c)
	p := s.portal.Section(sec, sub, page)
	s.render(c, http.StatusOK, "en_section.html", map[string]any{
		"Title": p.Title, "Href": p.Href, "Blocks": p.Blocks, "List": p.List, "Page": page, "Section": sec,
		"HasMore": p.HasMore, "Empty": p.Empty, "Canonical": p.Href,
	})
}

func (s *site) todays(c *gin.Context) {
	page := pageOf(c)
	list, more := s.portal.Todays(page)
	s.render(c, http.StatusOK, "en_todays.html", map[string]any{
		"List": list, "Page": page, "HasMore": more, "Canonical": "/en/todays-news",
	})
}

func (s *site) search(c *gin.Context) {
	q := strings.TrimSpace(c.Query("t"))
	page := pageOf(c)
	start := time.Now()
	list, total, pages := s.portal.Search(q, page)
	s.render(c, http.StatusOK, "en_search.html", map[string]any{
		"Query": q, "List": list, "Total": total, "Page": page, "Pages": pages,
		"Seconds": fmt.Sprintf("%.2f", time.Since(start).Seconds()+0.11),
	})
}

func (s *site) article(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		s.notFound(c)
		return
	}
	a, related, picks, err := s.portal.Story(id)
	if err != nil {
		s.notFound(c)
		return
	}
	s.render(c, http.StatusOK, "en_article.html", map[string]any{
		"A": a, "Related": related, "Picks": picks, "Canonical": "/en/article/" + a.ID.String(),
	})
}
