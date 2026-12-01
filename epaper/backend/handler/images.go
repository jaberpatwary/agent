package handler

import (
	"regexp"
	"strings"

	"bangla-news-aggregator/epaper/backend/domain"
)

var (
	epFigureRe = regexp.MustCompile(`(?is)<figure\b.*?</figure>`)
	epImgTagRe = regexp.MustCompile(`(?i)<img\b[^>]*>`)
	epImgSrcRe = regexp.MustCompile(`(?i)(<img\b[^>]*\bsrc=")([^"]+)(")`)
)

// textOnly is a story's text without its photos: what a page's box pours
// into its columns (a photo inside it would only be fetched for nothing).
func textOnly(html string) string {
	return epImgTagRe.ReplaceAllString(epFigureRe.ReplaceAllString(html, ""), "")
}

// smallPhotos is a story's text with its photos made smaller here.
func smallPhotos(html string) string {
	return epImgSrcRe.ReplaceAllStringFunc(html, func(m string) string {
		p := epImgSrcRe.FindStringSubmatch(m)
		return p[1] + strings.ReplaceAll(domain.EPImg(htmlUnescape(p[2]), 1000), "&", "&amp;") + p[3] + ` loading="lazy"`
	})
}

func htmlUnescape(s string) string { return strings.ReplaceAll(s, "&amp;", "&") }
