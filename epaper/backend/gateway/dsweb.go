package gateway

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	xhtml "golang.org/x/net/html"

	endomain "bangla-news-aggregator/english/backend/domain"
	"bangla-news-aggregator/epaper/backend/domain"
)

// parseDSPage reads a story page of the site: its kicker and headline, the
// section, byline and "Updated" line, the lead photo and its caption, and
// the story itself, every paragraph, subhead, quote, list and photo of it,
// as clean HTML; the page's advertisements and the site's own banners
// ("Tap here to add The Daily Star …") are left out.
func ParseDSPage(page, pageURL string) (domain.DSStory, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(page))
	if err != nil {
		return domain.DSStory{}, err
	}
	base, _ := url.Parse(domain.DSSite + "/")
	s := domain.DSStory{URL: pageURL, Path: SectionPath(pageURL)}
	h1 := doc.Find("h1").FilterFunction(func(_ int, h *goquery.Selection) bool { return domain.OneLine(h.Text()) != "" }).First()
	s.Title = domain.OneLine(h1.Text())
	if k := h1.Prev(); k.Is("span.color-red") {
		s.Kicker = domain.OneLine(k.Text())
	}
	meta := doc.Find(".block-article-meta-block").First()
	meta.Find("span").Each(func(_ int, sp *goquery.Selection) {
		t := domain.OneLine(sp.Text())
		_, v, ok := strings.Cut(t, ":")
		v = strings.TrimSpace(v)
		switch {
		case !ok:
		case strings.HasPrefix(t, "Updated"):
			s.Updated = v
		case strings.HasPrefix(t, "Published"):
			// The day only ("27 November 2026"): noon that day, Dhaka.
			if d, err := time.ParseInLocation("2 January 2006", v, endomain.Dhaka); err == nil {
				s.PublishedAt = d.Add(12 * time.Hour)
			}
		}
	})
	var names []string
	seen := map[string]bool{}
	doc.Find(".block-author-info-block span.font-medium").Each(func(_ int, sp *goquery.Selection) {
		// (A writer with no photo has the initial of the name set as one.)
		if n := domain.OneLine(sp.Text()); utf8.RuneCountInString(n) > 2 && !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	})
	s.Byline = strings.Join(names, " | ")
	if d, ok := doc.Find(`meta[name="description"]`).First().Attr("content"); ok {
		s.Lede = domain.OneLine(d)
	}
	if s.Lede == "" {
		s.Lede, _ = doc.Find(`meta[property="og:description"]`).First().Attr("content")
		s.Lede = domain.OneLine(s.Lede)
	}
	fi := doc.Find(".block-news-featured-image").First()
	if src, ok := fi.Find("[data-src]").First().Attr("data-src"); ok {
		s.Photo = absURL(base, src)
	}
	s.PhotoCaption = domain.OneLine(fi.Find(".image-caption").First().Text())
	if s.PhotoCaption == "" {
		if sub, ok := fi.Find("[data-sub-html]").First().Attr("data-sub-html"); ok {
			s.PhotoCaption = domain.OneLine(domain.StripTags(sub))
		}
	}
	bodySel := doc.Find(".block-field-blocknodenewsbody .text-formatted").First()
	if bodySel.Length() > 0 {
		s.Body, s.Chars = cleanBody(bodySel.Nodes[0], base)
	}
	s.Desk, s.DeskSure = domain.DeskOf(s.Path, s.Byline, s.Title, s.Lede)
	if s.Title == "" {
		return s, errors.New("no story on the page")
	}
	// A page with no text (a video, a special's index page) is kept too, so
	// it is not read again; the paper prints only stories with text.
	return s, nil
}

// sectionPath is a story address's section: the two parts of its path before
// the story's own ("news/bangladesh").
func SectionPath(u string) string {
	pu, err := url.Parse(u)
	if err != nil {
		return ""
	}
	parts := strings.Split(strings.Trim(pu.Path, "/"), "/")
	if len(parts) >= 3 {
		return parts[0] + "/" + parts[1]
	}
	if len(parts) == 2 {
		return parts[0]
	}
	return ""
}

func absURL(base *url.URL, raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || base == nil {
		return raw
	}
	return base.ResolveReference(u).String()
}

func attrOf(n *xhtml.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// leftOut: what the story's text does not hold — scripts, embeds, the page's
// advertisements and the site's own banners.
func leftOut(n *xhtml.Node) bool {
	switch n.Data {
	case "script", "style", "noscript", "iframe", "ins", "button", "svg", "form", "input", "video", "audio", "object", "embed", "template":
		return true
	}
	c := attrOf(n, "class")
	// (related-card-news: the site's "Read more" card of another story, set
	// in a story's text; the paper prints no such thing.)
	return strings.Contains(c, "hide-for-print") || strings.Contains(c, "rsi-dfp") || strings.Contains(c, "google-references-banner") ||
		strings.Contains(c, "visually-hidden") || strings.Contains(c, "related-card-news") || strings.Contains(c, "related-more-link")
}

// cleanBody writes a story's body as clean HTML — paragraphs, subheads,
// quotes, lists and photos with their captions; a table's rows become
// paragraphs — and returns it with the length of its text.
func cleanBody(root *xhtml.Node, base *url.URL) (string, int) {
	var b strings.Builder
	chars := 0
	para := func(tag, inner string) {
		if t := domain.PlainText(inner); t != "" {
			b.WriteString("<" + tag + ">" + inner + "</" + tag + ">\n")
			chars += len(t)
		}
	}
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == xhtml.TextNode {
				if t := domain.OneLine(c.Data); t != "" {
					para("p", html.EscapeString(t))
				}
				continue
			}
			if c.Type != xhtml.ElementNode || leftOut(c) {
				continue
			}
			switch c.Data {
			case "p":
				para("p", inlineHTML(c, base))
			case "h1", "h2":
				para("h2", inlineHTML(c, base))
			case "h3", "h4", "h5", "h6":
				para("h3", inlineHTML(c, base))
			case "blockquote":
				inner := blockText(c, base)
				if t := domain.PlainText(strings.ReplaceAll(inner, "</p><p>", " ")); t != "" {
					b.WriteString("<blockquote>" + inner + "</blockquote>\n")
					chars += len(t)
				}
			case "ul", "ol":
				var items []string
				for li := c.FirstChild; li != nil; li = li.NextSibling {
					if li.Type == xhtml.ElementNode && li.Data == "li" {
						in := inlineHTML(li, base)
						if t := domain.PlainText(in); t != "" {
							items = append(items, "<li>"+in+"</li>")
							chars += len(t)
						}
					}
				}
				if len(items) > 0 {
					b.WriteString("<" + c.Data + ">" + strings.Join(items, "") + "</" + c.Data + ">\n")
				}
			case "figure":
				if src := photoOf(c, base); src != "" {
					b.WriteString(`<figure><img src="` + html.EscapeString(src) + `" alt="">`)
					if cap := domain.OneLine(textOf(find(c, "figcaption"))); cap != "" {
						b.WriteString("<figcaption>" + html.EscapeString(cap) + "</figcaption>")
					}
					b.WriteString("</figure>\n")
				}
			case "img":
				if src := absURL(base, attrOf(c, "src")); src != "" && !strings.Contains(src, "/themes/") {
					b.WriteString(`<figure><img src="` + html.EscapeString(src) + `" alt=""></figure>` + "\n")
				}
			case "table":
				for _, tr := range findAll(c, "tr") {
					var cells []string
					for td := tr.FirstChild; td != nil; td = td.NextSibling {
						if td.Type == xhtml.ElementNode && (td.Data == "td" || td.Data == "th") {
							if t := domain.OneLine(textOf(td)); t != "" {
								cells = append(cells, html.EscapeString(t))
							}
						}
					}
					if len(cells) > 0 {
						para("p", strings.Join(cells, " | "))
					}
				}
			case "br", "hr":
			default: // div, span, section … hold blocks of their own
				walk(c)
			}
		}
	}
	walk(root)
	return b.String(), chars
}

// blockText is a quote's paragraphs.
func blockText(n *xhtml.Node, base *url.URL) string {
	var parts []string
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch {
			case c.Type == xhtml.TextNode:
				if t := domain.OneLine(c.Data); t != "" {
					parts = append(parts, "<p>"+html.EscapeString(t)+"</p>")
				}
			case c.Type != xhtml.ElementNode || leftOut(c):
			case c.Data == "p" || strings.HasPrefix(c.Data, "h"):
				if in := inlineHTML(c, base); domain.OneLine(domain.StripTags(in)) != "" {
					parts = append(parts, "<p>"+in+"</p>")
				}
			default:
				walk(c)
			}
		}
	}
	walk(n)
	return strings.Join(parts, "")
}

// inlineHTML is an element's words with their bold, italics and links.
func inlineHTML(n *xhtml.Node, base *url.URL) string {
	var b strings.Builder
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == xhtml.TextNode {
				b.WriteString(html.EscapeString(strings.ReplaceAll(c.Data, " ", " ")))
				continue
			}
			if c.Type != xhtml.ElementNode || leftOut(c) {
				continue
			}
			switch c.Data {
			case "b", "strong":
				b.WriteString("<b>")
				walk(c)
				b.WriteString("</b>")
			case "i", "em":
				b.WriteString("<i>")
				walk(c)
				b.WriteString("</i>")
			case "sup", "sub":
				b.WriteString("<" + c.Data + ">")
				walk(c)
				b.WriteString("</" + c.Data + ">")
			case "a":
				if href := absURL(base, attrOf(c, "href")); strings.HasPrefix(href, "http") {
					b.WriteString(`<a href="` + html.EscapeString(href) + `" target="_blank" rel="noopener nofollow">`)
					walk(c)
					b.WriteString("</a>")
				} else {
					walk(c)
				}
			case "br":
				b.WriteString("<br>")
			case "img", "picture", "figure":
			default:
				walk(c)
			}
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

// photoOf is a photo's full-size address: the gallery's original, else the
// image shown.
func photoOf(n *xhtml.Node, base *url.URL) string {
	var src string
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		for c := n.FirstChild; c != nil && src == ""; c = c.NextSibling {
			if c.Type != xhtml.ElementNode {
				continue
			}
			if v := attrOf(c, "data-src"); v != "" {
				src = absURL(base, v)
				return
			}
			if c.Data == "img" {
				if v := attrOf(c, "src"); v != "" {
					src = absURL(base, v)
					return
				}
			}
			walk(c)
		}
	}
	walk(n)
	return src
}

func find(n *xhtml.Node, tag string) *xhtml.Node {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == xhtml.ElementNode && c.Data == tag {
			return c
		}
		if f := find(c, tag); f != nil {
			return f
		}
	}
	return nil
}

func findAll(n *xhtml.Node, tag string) []*xhtml.Node {
	var out []*xhtml.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == xhtml.ElementNode && c.Data == tag {
			out = append(out, c)
			continue
		}
		out = append(out, findAll(c, tag)...)
	}
	return out
}

func textOf(n *xhtml.Node) string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == xhtml.TextNode {
				b.WriteString(c.Data)
				b.WriteString(" ")
			} else if c.Type == xhtml.ElementNode && !leftOut(c) {
				walk(c)
			}
		}
	}
	walk(n)
	return b.String()
}

var storyLink = regexp.MustCompile(`^/[a-z0-9-]+/[a-z0-9/-]*-\d{6,}$`)

// homeOrder is the story links of a home page in its order, and the
// Editor's Picks among them (video pages, which print nothing, left out).
func HomeOrder(page string) (order []string, picks map[string]bool, err error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(page))
	if err != nil {
		return nil, nil, err
	}
	picks = map[string]bool{}
	seen := map[string]bool{}
	doc.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		href = strings.TrimSuffix(strings.TrimPrefix(href, domain.DSSite), "/")
		if !storyLink.MatchString(href) || strings.HasPrefix(href, "/star-multimedia/") {
			return
		}
		u := domain.DSSite + href
		if a.Closest(".block-most-popular, .block-most-viewed, .most-popular-layout-2").Length() > 0 {
			picks[u] = true
		}
		if !seen[u] {
			seen[u] = true
			order = append(order, u)
		}
	})
	return order, picks, nil
}

// DSReadRules is the version of the rules a story's page is read by: a
// story read by older rules is read again (DSFetcher), so its text is what
// the rules take now (2: no "Read more" card of another story).
const DSReadRules = 2

// DSEntry is one story the site's sitemap lists.
type DSEntry struct {
	URL       string
	Title     string
	Published time.Time
}

// DSWeb reads The Daily Star's website (domain.DSSite): its Google News
// sitemap, its story pages, its home page and its section pages.
type DSWeb struct {
	client *http.Client
	Site   string
}

// NewDSWeb is the website at domain.DSSite.
func NewDSWeb() *DSWeb {
	return &DSWeb{client: &http.Client{Timeout: 40 * time.Second}, Site: domain.DSSite}
}

// Get reads one page of the site.
func (w *DSWeb) Get(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	res, err := w.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", u, res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 8<<20))
}

// Sitemap lists the stories of the site's Google News sitemap.
func (w *DSWeb) Sitemap(ctx context.Context) ([]DSEntry, error) {
	body, err := w.Get(ctx, w.Site+"/googlenews.xml")
	if err != nil {
		return nil, err
	}
	var sm struct {
		URLs []struct {
			Loc  string `xml:"loc"`
			News struct {
				Date  string `xml:"publication_date"`
				Title string `xml:"title"`
			} `xml:"news"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal(body, &sm); err != nil {
		return nil, fmt.Errorf("sitemap: %w", err)
	}
	out := make([]DSEntry, 0, len(sm.URLs))
	for _, u := range sm.URLs {
		loc := strings.TrimSpace(u.Loc)
		if !strings.HasPrefix(loc, w.Site+"/") {
			continue
		}
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(u.News.Date))
		if err != nil {
			continue
		}
		out = append(out, DSEntry{URL: loc, Title: strings.TrimSpace(html.UnescapeString(u.News.Title)), Published: t})
	}
	return out, nil
}

// Story reads one story's page, by the present rules (DSReadRules).
func (w *DSWeb) Story(ctx context.Context, e DSEntry) (domain.DSStory, error) {
	body, err := w.Get(ctx, e.URL)
	if err != nil {
		return domain.DSStory{}, err
	}
	s, err := ParseDSPage(string(body), e.URL)
	if err != nil && e.Title != "" && s.URL != "" {
		s.Title, err = e.Title, nil // the sitemap names it
	}
	if err != nil {
		return domain.DSStory{}, err
	}
	if !e.Published.IsZero() {
		s.PublishedAt = e.Published // the sitemap's exact time; else the page's day
	}
	s.FetchedAt, s.Rules = time.Now(), DSReadRules
	return s, nil
}

// Home reads the home page: its stories in order, and those it picks.
func (w *DSWeb) Home(ctx context.Context) ([]string, map[string]bool, error) {
	body, err := w.Get(ctx, w.Site+"/")
	if err != nil {
		return nil, nil, err
	}
	return HomeOrder(string(body))
}

var sectionLink = regexp.MustCompile(`href="(/[a-z0-9-]+/[a-z0-9/-]*-\d{6,})"`)

// SectionLinks is the story addresses a section page lists.
func (w *DSWeb) SectionLinks(ctx context.Context, page string) ([]string, error) {
	body, err := w.Get(ctx, w.Site+page)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, m := range sectionLink.FindAllStringSubmatch(string(body), -1) {
		out = append(out, w.Site+m[1])
	}
	return out, nil
}
