package handler

import (
	"encoding/json"
	"encoding/xml"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"bangla-news-aggregator/internal/domain"
	"bangla-news-aggregator/internal/imagestore"
	"bangla-news-aggregator/internal/repository"
	"bangla-news-aggregator/internal/usecase"
)

// PublicHandler serves the reader-facing pages: homepage, category feeds,
// and individual article pages.
type PublicHandler struct {
	articleUC usecase.ArticleUsecase
	popular   repository.PopularRepository // optional; the source outlets' most-read lists
	baseURL   string                       // may be empty if PUBLIC_BASE_URL isn't configured; callers fall back to relative URLs
	photoOK   func(string) bool            // optional: false when a story's cached photo is gone

	// The categories' published stories, counted for the readers' choice
	// of categories (topics.go).
	topicMu     sync.Mutex
	topicAt     time.Time
	topicCounts map[string]int64
}

func NewPublicHandler(articleUC usecase.ArticleUsecase, baseURL string) *PublicHandler {
	return &PublicHandler{articleUC: articleUC, baseURL: strings.TrimRight(baseURL, "/")}
}

// SetPhotoCheck makes the listings skip stories whose cached photo is gone.
func (h *PublicHandler) SetPhotoCheck(dir string, backup imagestore.Backup) {
	h.photoOK = photoCheck(dir, backup)
}

// withPhotos drops the stories whose photo cannot be served and keeps at most
// max (0 means all).
func (h *PublicHandler) withPhotos(list []domain.Article, max int) []domain.Article {
	if h.photoOK == nil {
		if max > 0 && len(list) > max {
			return list[:max]
		}
		return list
	}
	out := make([]domain.Article, 0, len(list))
	for _, a := range list {
		if h.photoOK(a.ImageURL) {
			out = append(out, a)
		}
	}
	if max > 0 && len(out) > max {
		out = out[:max]
	}
	return out
}

// homeCategories are the front page's category blocks, in the Daily Star
// Bangla layout: the blocks take the stories they need from each list.
var homeCategories = []string{"bangladesh", "international", "opinion", "sports", "business", "entertainment", "lifestyle", "technology", "analysis", "literature", "education", "environment"}

// Home renders the front page, a category, search results, or (at /latest)
// every story newest first.
func (h *PublicHandler) Home(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	category := c.Query("category")
	query := c.Query("q")
	latest := c.FullPath() == "/latest"
	if query != "" {
		// Searches live at /search, as on The Daily Star.
		c.Redirect(http.StatusMovedPermanently, "/search?t="+url.QueryEscape(query))
		return
	}

	// The reader's choice of categories (topics.go): a category outside it
	// says so, with the way to add it; every other list holds only the
	// chosen categories' stories.
	t := topicsOf(c)
	// The front page asks for the categories first, on a page of its own,
	// whenever the reader comes into the portal by it, and on a first visit
	// (topics.go: asksFirst).
	if c.Request.URL.Path == "/" && category == "" && page == 1 {
		if asksFirst(c, t) {
			h.startPage(c, t)
			return
		}
		if c.Query("skip") != "" {
			putAside(c)
		}
	}
	if category != "" && !t.Shows(category) {
		c.HTML(http.StatusOK, "index.html", h.withTopics(c, t, gin.H{
			"NotChosen": true, "Category": category, "HeaderNews": h.headerNews(t), "Page": 1,
		}))
		return
	}
	listCat := category
	if listCat == "" {
		listCat = t.Filter()
	}

	var articles []domain.Article
	var total int64
	var err error
	if query != "" {
		articles, total, err = h.articleUC.Search(page, 20, query, listCat, "published")
	} else {
		articles, total, err = h.articleUC.List(page, 20, listCat, "published")
	}
	articles = h.withPhotos(articles, 0)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{"message": "নিবন্ধ লোড করা যায়নি"})
		return
	}

	front := page == 1 && category == "" && query == "" && !latest
	cats := map[string][]domain.Article{}
	if front {
		// (With a choice of a few categories, the top of the page holds most
		// of their newest stories: their blocks take those it does not.)
		lead := part(articles, 0, 17)
		for _, key := range homeCategories {
			if !t.Shows(key) {
				continue
			}
			if list, _, err := h.articleUC.List(1, 14, key, "published"); err == nil {
				list = h.withPhotos(list, 0)
				if t.Any() {
					list = without(list, lead)
				}
				cats[key] = list
			}
		}
		// সংস্কৃতি and বিশ্লেষণ are thin in the outlets' feeds; like The Daily
		// Star's own সংস্কৃতি (arts, music, film), they take the stories the front page
		// has not shown yet: বিনোদন beyond its column, মতামত beyond its box.
		// (Not for a reader's choice: those are other categories' stories.)
		if !t.Any() {
			cats["literature"] = topUp(cats["literature"], part(cats["entertainment"], 5, 14), 12)
			cats["analysis"] = topUp(cats["analysis"], part(cats["opinion"], 2, 14), 5)
		}
	}
	// A section page, as on The Daily Star: its sub-section blocks on the
	// first page, then the stories they did not show as a list, 20 a page.
	var blocks []Block
	tabLatest := part(articles, 0, 5)
	if category != "" && !latest {
		pool := h.categoryPool(category)
		blocks = buildBlocks(category, categoryBlocks[category], pool)
		rest := unused(pool, blocks)
		articles = part(rest, (page-1)*20, page*20)
		total = int64(len(rest))
		tabLatest = part(pool, 0, 5)
		if page > 1 {
			blocks = nil
		}
	}
	mostRead := h.mostRead(listCat, 5)
	var videos []MultimediaItem
	if front && !t.Any() { // (the videos have no category: not for a reader's choice)
		videos = multimedia.get()
	}

	c.HTML(http.StatusOK, "index.html", h.withTopics(c, t, gin.H{
		"Front":        front,
		"Multimedia":   videos,
		"Blocks":       blocks,
		"TabBeside":    len(blocks) > 0 && (blocks[0].Layout == 8 || blocks[0].Layout == 9),
		"TabLatest":    tabLatest,
		"ListOnly":     category != "" && len(categoryBlocks[category]) == 0,
		"Latest":       latest,
		"Cat":          cats,
		"MostRead":     mostRead,
		"HeaderNews":   h.headerNews(t),
		"Articles":     articles,
		"Total":        total,
		"Page":         page,
		"Category":     category,
		"Query":        query,
		"HasMore":      int64(page*20) < total,
		"CanonicalURL": h.absoluteURL("/"),
		"BaseURL":      h.baseURL,
	}))
}

// headerNews are the three newest stories shown in every page's masthead
// (of the reader's chosen categories, if they chose).
func (h *PublicHandler) headerNews(t Topics) []domain.Article {
	list, _, err := h.articleUC.List(1, 8, t.Filter(), "published")
	if err != nil {
		return nil
	}
	return h.withPhotos(list, 3)
}

// ArticleDetail renders a single article by ID.
func (h *PublicHandler) ArticleDetail(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{"message": "নিবন্ধ খুঁজে পাওয়া যায়নি"})
		return
	}

	article, err := h.articleUC.GetByID(id)
	if err != nil || article == nil || article.Status != "published" {
		c.HTML(http.StatusNotFound, "error.html", gin.H{"message": "নিবন্ধ খুঁজে পাওয়া যায়নি"})
		return
	}

	h.articleUC.RecordView(article.ID)

	// The story itself is shown whatever the reader's choice of categories;
	// the stories around it are of the chosen categories (topics.go).
	t := topicsOf(c)
	limit := 5
	if t.Any() {
		limit = 12
	}
	related, err := h.articleUC.Related(article, limit)
	if err != nil {
		// Related stories are a nice-to-have, not essential to the page —
		// log and continue rather than failing the whole article view.
		related = nil
	}
	if t.Any() {
		related = t.only(related)
		if len(related) < 5 {
			if more, _, err := h.articleUC.List(1, 10, t.Filter(), "published"); err == nil {
				related = fillUp(related, more, article.ID, 5)
			}
		}
		related = part(related, 0, 5)
	}

	var tags []string
	for _, t := range strings.Split(article.Tags, ",") {
		if t = strings.TrimSpace(t); t != "" {
			tags = append(tags, t)
		}
	}

	// Where the story stands on its outlet's own most-read list, and how
	// often it was read there, if the outlet says.
	var popular domain.PopularStory
	if h.popular != nil {
		popular, _ = h.popular.RankOf(article.SourceURL, time.Now().Add(-popularFresh))
	}

	// The first related story sits inside the text, as "আরও পড়ুন".
	head, tail := splitBody(article.Content, 2)
	var more *domain.Article
	if len(related) > 0 && tail != "" {
		more, related = &related[0], related[1:]
	}

	var latest []domain.Article
	if list, _, err := h.articleUC.List(1, 10, t.Filter(), "published"); err == nil {
		for _, a := range list {
			if a.ID != article.ID && len(latest) < 5 {
				latest = append(latest, a)
			}
		}
	}

	canonicalURL := h.absoluteURL("/article/" + article.ID.String())
	c.HTML(http.StatusOK, "article.html", h.withTopics(c, t, gin.H{
		"Article":      article,
		"Category":     article.Category,
		"Tags":         tags,
		"Related":      related,
		"Latest":       latest,
		"HeaderNews":   h.headerNews(t),
		"CanonicalURL": canonicalURL,
		"BaseURL":      h.baseURL,
		"JSONLD":       newsArticleJSONLD(article, canonicalURL),
		"BodyHead":     head,
		"BodyTail":     tail,
		"MoreRead":     more,
		"Popular":      popular,
	}))
}

// newsArticleJSONLD builds the schema.org NewsArticle structured-data block
// Google News/Discover look for. Marshaled server-side (see the comment in
// article.html) rather than interpolated field-by-field in the template.
type jsonLDPerson struct {
	Type string `json:"@type"`
	Name string `json:"name"`
}

// authorList credits the portal's own news desk. The originating outlet is
// deliberately not exposed on public pages (it stays in the admin panel).
func authorList(_ *domain.Article) []jsonLDPerson {
	return []jsonLDPerson{{Type: "Organization", Name: "অনলাইন ডেস্ক"}}
}

func newsArticleJSONLD(a *domain.Article, canonicalURL string) template.JS {
	doc := struct {
		Context       string         `json:"@context"`
		Type          string         `json:"@type"`
		Headline      string         `json:"headline"`
		Description   string         `json:"description,omitempty"`
		Image         []string       `json:"image,omitempty"`
		DatePublished string         `json:"datePublished"`
		DateModified  string         `json:"dateModified"`
		Author        []jsonLDPerson `json:"author"`
		Publisher     jsonLDPerson   `json:"publisher"`
		MainEntity    *struct {
			Type string `json:"@type"`
			ID   string `json:"@id"`
		} `json:"mainEntityOfPage,omitempty"`
	}{
		Context:       "https://schema.org",
		Type:          "NewsArticle",
		Headline:      a.Title,
		Description:   stripHTML(a.Summary),
		DatePublished: a.PublishedAt.Format(time.RFC3339),
		DateModified:  a.UpdatedAt.Format(time.RFC3339),
		Author:        authorList(a),
		Publisher:     jsonLDPerson{Type: "Organization", Name: siteName},
	}
	if a.ImageURL != "" {
		doc.Image = []string{a.ImageURL}
	}
	if canonicalURL != "" {
		doc.MainEntity = &struct {
			Type string `json:"@type"`
			ID   string `json:"@id"`
		}{Type: "WebPage", ID: canonicalURL}
	}

	raw, err := json.Marshal(doc)
	if err != nil {
		return ""
	}
	// json.Marshal already escapes everything that matters inside a
	// <script> element (HTML-special bytes are escaped by default), so this
	// is safe to mark as trusted JS and emit verbatim.
	return template.JS(raw)
}

// Suggest handles GET /api/suggest?q= — headline suggestions for the search box.
func (h *PublicHandler) Suggest(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	if len([]rune(q)) < 2 {
		c.JSON(http.StatusOK, gin.H{"items": []any{}})
		return
	}
	articles, _, err := h.articleUC.Search(1, 6, q, topicsOf(c).Filter(), "published")
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"items": []any{}})
		return
	}
	type suggestion struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		Image    string `json:"image"`
		Category string `json:"category"`
		Ago      string `json:"ago"`
	}
	items := make([]suggestion, 0, len(articles))
	for _, a := range articles {
		items = append(items, suggestion{ID: a.ID.String(), Title: a.Title, Image: a.ImageURL, Category: categoryLabel(a.Category), Ago: banglaTimeAgo(a.PublishedAt)})
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// Saved renders the reader's bookmarks page; the list itself lives in the
// browser (localStorage) and is drawn client-side.
func (h *PublicHandler) Saved(c *gin.Context) {
	t := topicsOf(c)
	c.HTML(http.StatusOK, "saved.html", h.withTopics(c, t, gin.H{"Category": "__saved", "HeaderNews": h.headerNews(t)}))
}

// HealthCheck is a simple liveness probe for Render.com / uptime monitors.
func (h *PublicHandler) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// absoluteURL joins the configured public base URL with a path. If no base
// URL is configured it returns the relative path unchanged — templates then
// simply omit the tags that require an absolute URL (see article.html).
func (h *PublicHandler) absoluteURL(path string) string {
	if h.baseURL == "" {
		return path
	}
	return h.baseURL + path
}

// sitemapURLSet / sitemapURL model the minimal sitemap.xml schema
// (https://www.sitemaps.org/protocol.html) that search engines expect.
type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	Xmlns   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

// Sitemap serves /sitemap.xml so search engines can discover every published
// article without crawling pagination. Requires PUBLIC_BASE_URL to be set;
// without it there is no valid absolute URL to advertise, so it 503s with an
// explanation rather than emitting a sitemap full of relative paths that
// search engines would reject anyway.
func (h *PublicHandler) Sitemap(c *gin.Context) {
	if h.baseURL == "" {
		c.String(http.StatusServiceUnavailable, "sitemap.xml requires PUBLIC_BASE_URL to be configured")
		return
	}
	// 1000 most recent published articles is a reasonable cap for a single
	// sitemap file; a site this size doesn't need sitemap index/pagination.
	articles, _, err := h.articleUC.List(1, 1000, "", "published")
	if err != nil {
		c.String(http.StatusInternalServerError, "could not load articles")
		return
	}
	urlSet := sitemapURLSet{Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	urlSet.URLs = append(urlSet.URLs, sitemapURL{Loc: h.absoluteURL("/"), LastMod: time.Now().Format("2006-01-02")})
	for _, a := range articles {
		urlSet.URLs = append(urlSet.URLs, sitemapURL{
			Loc:     h.absoluteURL("/article/" + a.ID.String()),
			LastMod: a.UpdatedAt.Format("2006-01-02"),
		})
	}
	c.Header("Content-Type", "application/xml; charset=utf-8")
	c.XML(http.StatusOK, urlSet)
}

// Google News Sitemap XML types: https://developers.google.com/search/docs/crawling-indexing/sitemaps/news-sitemap
// This is a DIFFERENT schema from the general /sitemap.xml above — it needs
// the news: namespace and only covers articles from the last 48 hours
// (Google ignores older entries in this particular file; they're still
// discoverable via the general sitemap and normal crawling).
type newsSitemapURLSet struct {
	XMLName xml.Name         `xml:"urlset"`
	Xmlns   string           `xml:"xmlns,attr"`
	News    string           `xml:"xmlns:news,attr"`
	URLs    []newsSitemapURL `xml:"url"`
}

type newsSitemapURL struct {
	Loc  string             `xml:"loc"`
	News newsSitemapArticle `xml:"news:news"`
}

type newsSitemapArticle struct {
	Publication     newsSitemapPublication `xml:"news:publication"`
	PublicationDate string                 `xml:"news:publication_date"`
	Title           string                 `xml:"news:title"`
}

type newsSitemapPublication struct {
	Name     string `xml:"news:name"`
	Language string `xml:"news:language"`
}

// NewsSitemap serves /sitemap-news.xml for Google News discovery, separate
// from the general /sitemap.xml. Same PUBLIC_BASE_URL requirement.
func (h *PublicHandler) NewsSitemap(c *gin.Context) {
	if h.baseURL == "" {
		c.String(http.StatusServiceUnavailable, "sitemap-news.xml requires PUBLIC_BASE_URL to be configured")
		return
	}
	// Google News sitemaps are capped at 1000 URLs and should only list
	// recent articles; we fetch generously and filter to the last 48 hours.
	articles, _, err := h.articleUC.List(1, 1000, "", "published")
	if err != nil {
		c.String(http.StatusInternalServerError, "could not load articles")
		return
	}
	cutoff := time.Now().Add(-48 * time.Hour)
	urlSet := newsSitemapURLSet{
		Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9",
		News:  "http://www.google.com/schemas/sitemap-news/0.9",
	}
	for _, a := range articles {
		if a.PublishedAt.Before(cutoff) {
			continue
		}
		urlSet.URLs = append(urlSet.URLs, newsSitemapURL{
			Loc: h.absoluteURL("/article/" + a.ID.String()),
			News: newsSitemapArticle{
				Publication:     newsSitemapPublication{Name: siteName, Language: "bn"},
				PublicationDate: a.PublishedAt.Format(time.RFC3339),
				Title:           a.Title,
			},
		})
	}
	c.Header("Content-Type", "application/xml; charset=utf-8")
	c.XML(http.StatusOK, urlSet)
}

// Robots serves /robots.txt, pointing crawlers at the sitemap when one is
// available.
func (h *PublicHandler) Robots(c *gin.Context) {
	body := "User-agent: *\nAllow: /\nDisallow: /admin/\n"
	if h.baseURL != "" {
		body += "Sitemap: " + h.baseURL + "/sitemap.xml\n"
		body += "Sitemap: " + h.baseURL + "/sitemap-news.xml\n"
	}
	c.String(http.StatusOK, body)
}

// LatestCheck returns the newest published article (of the listing the
// reader is on) so an open page can offer "new news arrived". It always
// looks at the first page: new stories land on top.
func (h *PublicHandler) LatestCheck(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	category := c.Query("category")
	if category == "" {
		category = topicsOf(c).Filter() // (the front page of a reader's choice)
	}
	query := c.Query("q")
	var articles []domain.Article
	var total int64
	var err error
	if query != "" {
		articles, total, err = h.articleUC.Search(1, 1, query, category, "published")
	} else {
		articles, total, err = h.articleUC.List(1, 1, category, "published")
	}
	if err != nil || len(articles) == 0 {
		c.JSON(http.StatusOK, gin.H{
			"total":        total,
			"latest_id":    "",
			"latest_title": "",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"total":        total,
		"latest_id":    articles[0].ID.String(),
		"latest_title": articles[0].Title,
		"published_at": articles[0].PublishedAt,
	})
}

// SetPopular gives the "most read" box the source outlets' own lists.
func (h *PublicHandler) SetPopular(repo repository.PopularRepository) { h.popular = repo }

// mostRead fills a section's (or, with no category, the front page's)
// "সর্বাধিক পঠিত": stories on the source outlets' own most-read lists first,
// then this portal's most read in that section.
func (h *PublicHandler) mostRead(category string, limit int) []domain.RankedArticle {
	var out []domain.RankedArticle
	seen := map[uuid.UUID]bool{}
	add := func(a domain.RankedArticle) {
		if len(out) < limit && !seen[a.ID] {
			seen[a.ID] = true
			out = append(out, a)
		}
	}
	if h.popular != nil {
		list, _ := h.popular.Published(category, time.Now().Add(-popularFresh), limit)
		for _, a := range list {
			add(a)
		}
	}
	if len(out) < limit {
		own, _ := h.articleUC.MostRead(category, limit)
		for _, a := range own {
			add(domain.RankedArticle{Article: a})
		}
	}
	return out
}

// searchPageSize is how many results a search page lists, as Google's
// search box on The Daily Star does.
const searchPageSize = 10

// Search handles GET /search?t= — The Daily Star's search page.
func (h *PublicHandler) Search(c *gin.Context) {
	query := strings.TrimSpace(c.Query("t"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	start := time.Now()
	t := topicsOf(c)
	var results []domain.Article
	var total int64
	if query != "" {
		var err error
		results, total, err = h.articleUC.Search(page, searchPageSize, query, t.Filter(), "published")
		if err != nil {
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{"message": "খোঁজা যায়নি"})
			return
		}
	}
	pages := int((total + searchPageSize - 1) / searchPageSize)
	if pages > 10 {
		pages = 10
	}
	c.HTML(http.StatusOK, "search.html", h.withTopics(c, t, gin.H{
		"Query":      query,
		"Results":    results,
		"Total":      total,
		"Page":       page,
		"Pages":      pages,
		"Seconds":    time.Since(start).Seconds(),
		"HeaderNews": h.headerNews(t),
	}))
}
