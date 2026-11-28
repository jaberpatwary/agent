package english

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	xhtml "golang.org/x/net/html"
	"gorm.io/gorm"
)

// Step 1 of the e-paper made from The Daily Star's website: reading every
// story the site publishes. The site's Google News sitemap lists its stories
// of the last two days; each new one is read from its page, whole, and kept
// in ds_stories with the desk it comes from. One page at a time, with a pause
// between pages, every 20 minutes.

const (
	dsSite    = "https://www.thedailystar.net"
	dsSitemap = dsSite + "/googlenews.xml"
)

type dsFetcher struct {
	db     *gorm.DB
	client *http.Client
	site   string
	pause  time.Duration
}

func newDSFetcher(db *gorm.DB) *dsFetcher {
	return &dsFetcher{db: db, client: &http.Client{Timeout: 40 * time.Second}, site: dsSite, pause: 1500 * time.Millisecond}
}

// startDSFetcher reads the site now and every 20 minutes after: its home
// page's order (dsrank.go), then the new stories.
func startDSFetcher(db *gorm.DB) {
	f := newDSFetcher(db)
	go func() {
		time.Sleep(20 * time.Second)
		reDesk(db)
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 18*time.Minute)
			if _, err := f.sampleHome(ctx); err != nil {
				log.Printf("[ds] home page: %v", err)
			}
			if n, err := f.run(ctx); err != nil {
				log.Printf("[ds] The Daily Star: %v (%d new stories read)", err, n)
			} else if n > 0 {
				log.Printf("[ds] The Daily Star: %d new stories read", n)
			}
			cancel()
			time.Sleep(20 * time.Minute)
		}
	}()
	log.Printf("[ds] The Daily Star's stories are read from %s every 20 minutes", dsSitemap)
}

// dsEntry is one story the sitemap lists.
type dsEntry struct {
	URL       string
	Title     string
	Published time.Time
}

// run reads the stories the sitemap lists that are not kept yet, oldest
// first, and returns how many it kept.
func (f *dsFetcher) run(ctx context.Context) (int, error) {
	entries, err := f.sitemap(ctx)
	if err != nil {
		return 0, err
	}
	urls := make([]string, len(entries))
	for i, e := range entries {
		urls[i] = e.URL
	}
	var have []string
	if len(urls) > 0 {
		f.db.Model(&DSStory{}).Where("url IN ?", urls).Pluck("url", &have)
	}
	known := map[string]bool{}
	for _, u := range have {
		known[u] = true
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Published.Before(entries[j].Published) })
	n := 0
	for _, e := range entries {
		if known[e.URL] {
			continue
		}
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		s, err := f.story(ctx, e)
		if err != nil {
			log.Printf("[ds] %s: %v", e.URL, err)
		} else if err := f.db.Create(&s).Error; err != nil {
			log.Printf("[ds] %s: %v", e.URL, err)
		} else {
			n++
		}
		select {
		case <-ctx.Done():
			return n, ctx.Err()
		case <-time.After(f.pause):
		}
	}
	return n, nil
}

// refresh reads again the stories published since the given time, so the
// edition prints them as the site has them last (a story is often added to
// during the day).
func (f *dsFetcher) refresh(ctx context.Context, since time.Time) (int, error) {
	var list []DSStory
	f.db.Where("published_at >= ? AND desk <> ?", since, deskVideo).Order("published_at").Find(&list)
	n := 0
	for _, old := range list {
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		s, err := f.story(ctx, dsEntry{URL: old.URL, Title: old.Title, Published: old.PublishedAt})
		if err == nil && s.Chars > 0 {
			s.ID, s.CreatedAt = old.ID, old.CreatedAt
			if f.db.Save(&s).Error == nil {
				n++
			}
		}
		select {
		case <-ctx.Done():
			return n, ctx.Err()
		case <-time.After(f.pause):
		}
	}
	return n, nil
}

// sitemap lists the stories of the site's Google News sitemap.
func (f *dsFetcher) sitemap(ctx context.Context) ([]dsEntry, error) {
	body, err := f.get(ctx, f.site+"/googlenews.xml")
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
	out := make([]dsEntry, 0, len(sm.URLs))
	for _, u := range sm.URLs {
		loc := strings.TrimSpace(u.Loc)
		if !strings.HasPrefix(loc, f.site+"/") {
			continue
		}
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(u.News.Date))
		if err != nil {
			continue
		}
		out = append(out, dsEntry{URL: loc, Title: strings.TrimSpace(html.UnescapeString(u.News.Title)), Published: t})
	}
	return out, nil
}

func (f *dsFetcher) get(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	res, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", u, res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 8<<20))
}

// story reads one story's page.
func (f *dsFetcher) story(ctx context.Context, e dsEntry) (DSStory, error) {
	body, err := f.get(ctx, e.URL)
	if err != nil {
		return DSStory{}, err
	}
	s, err := parseDSPage(string(body), e.URL)
	if err != nil && e.Title != "" && s.URL != "" {
		s.Title, err = e.Title, nil // the sitemap names it
	}
	if err != nil {
		return DSStory{}, err
	}
	s.PublishedAt = e.Published
	s.FetchedAt = time.Now()
	return s, nil
}

// parseDSPage reads a story page of the site: its kicker and headline, the
// section, byline and "Updated" line, the lead photo and its caption, and
// the story itself, every paragraph, subhead, quote, list and photo of it,
// as clean HTML; the page's advertisements and the site's own banners
// ("Tap here to add The Daily Star …") are left out.
func parseDSPage(page, pageURL string) (DSStory, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(page))
	if err != nil {
		return DSStory{}, err
	}
	base, _ := url.Parse(dsSite + "/")
	s := DSStory{URL: pageURL, Path: sectionPath(pageURL)}
	h1 := doc.Find("h1").FilterFunction(func(_ int, h *goquery.Selection) bool { return oneLine(h.Text()) != "" }).First()
	s.Title = oneLine(h1.Text())
	if k := h1.Prev(); k.Is("span.color-red") {
		s.Kicker = oneLine(k.Text())
	}
	meta := doc.Find(".block-article-meta-block").First()
	meta.Find("span").Each(func(_ int, sp *goquery.Selection) {
		if t := oneLine(sp.Text()); strings.HasPrefix(t, "Updated") {
			if _, v, ok := strings.Cut(t, ":"); ok {
				s.Updated = strings.TrimSpace(v)
			}
		}
	})
	var names []string
	seen := map[string]bool{}
	doc.Find(".block-author-info-block span.font-medium").Each(func(_ int, sp *goquery.Selection) {
		if n := oneLine(sp.Text()); n != "" && !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	})
	s.Byline = strings.Join(names, " | ")
	if d, ok := doc.Find(`meta[name="description"]`).First().Attr("content"); ok {
		s.Lede = oneLine(d)
	}
	if s.Lede == "" {
		s.Lede, _ = doc.Find(`meta[property="og:description"]`).First().Attr("content")
		s.Lede = oneLine(s.Lede)
	}
	fi := doc.Find(".block-news-featured-image").First()
	if src, ok := fi.Find("[data-src]").First().Attr("data-src"); ok {
		s.Photo = absURL(base, src)
	}
	s.PhotoCaption = oneLine(fi.Find(".image-caption").First().Text())
	if s.PhotoCaption == "" {
		if sub, ok := fi.Find("[data-sub-html]").First().Attr("data-sub-html"); ok {
			s.PhotoCaption = oneLine(stripTags(sub))
		}
	}
	bodySel := doc.Find(".block-field-blocknodenewsbody .text-formatted").First()
	if bodySel.Length() > 0 {
		s.Body, s.Chars = cleanBody(bodySel.Nodes[0], base)
	}
	s.Desk, s.DeskSure = deskOf(s.Path, s.Byline, s.Title, s.Lede)
	if s.Title == "" {
		return s, errors.New("no story on the page")
	}
	// A page with no text (a video, a special's index page) is kept too, so
	// it is not read again; the paper prints only stories with text.
	return s, nil
}

// sectionPath is a story address's section: the two parts of its path before
// the story's own ("news/bangladesh").
func sectionPath(u string) string {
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

func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, " ", " ")), " ")
}

func stripTags(s string) string { return tagStrip.ReplaceAllString(s, " ") }

// plainText is inline HTML's words, as they read: its tags taken out (a line
// break is a space).
func plainText(s string) string {
	s = strings.ReplaceAll(s, "<br>", " ")
	return oneLine(html.UnescapeString(tagStrip.ReplaceAllString(s, "")))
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
	return strings.Contains(c, "hide-for-print") || strings.Contains(c, "rsi-dfp") || strings.Contains(c, "google-references-banner") ||
		strings.Contains(c, "visually-hidden")
}

// cleanBody writes a story's body as clean HTML — paragraphs, subheads,
// quotes, lists and photos with their captions; a table's rows become
// paragraphs — and returns it with the length of its text.
func cleanBody(root *xhtml.Node, base *url.URL) (string, int) {
	var b strings.Builder
	chars := 0
	para := func(tag, inner string) {
		if t := plainText(inner); t != "" {
			b.WriteString("<" + tag + ">" + inner + "</" + tag + ">\n")
			chars += len(t)
		}
	}
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == xhtml.TextNode {
				if t := oneLine(c.Data); t != "" {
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
				if t := plainText(strings.ReplaceAll(inner, "</p><p>", " ")); t != "" {
					b.WriteString("<blockquote>" + inner + "</blockquote>\n")
					chars += len(t)
				}
			case "ul", "ol":
				var items []string
				for li := c.FirstChild; li != nil; li = li.NextSibling {
					if li.Type == xhtml.ElementNode && li.Data == "li" {
						in := inlineHTML(li, base)
						if t := plainText(in); t != "" {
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
					if cap := oneLine(textOf(find(c, "figcaption"))); cap != "" {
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
							if t := oneLine(textOf(td)); t != "" {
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
				if t := oneLine(c.Data); t != "" {
					parts = append(parts, "<p>"+html.EscapeString(t)+"</p>")
				}
			case c.Type != xhtml.ElementNode || leftOut(c):
			case c.Data == "p" || strings.HasPrefix(c.Data, "h"):
				if in := inlineHTML(c, base); oneLine(stripTags(in)) != "" {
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
