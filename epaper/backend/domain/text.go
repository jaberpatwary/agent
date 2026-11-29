package domain

import (
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var TagStrip = regexp.MustCompile(`<[^>]*>`)

func OneLine(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, " ", " ")), " ")
}

func StripTags(s string) string { return TagStrip.ReplaceAllString(s, " ") }

// plainText is inline HTML's words, as they read: its tags taken out (a line
// break is a space).
func PlainText(s string) string {
	s = strings.ReplaceAll(s, "<br>", " ")
	return OneLine(html.UnescapeString(TagStrip.ReplaceAllString(s, "")))
}

// epImgHost tells a photo is the site's own: only those are made smaller
// here (this is no open proxy).
func EPImgHost(u string) bool {
	p, err := url.Parse(u)
	if err != nil || (p.Scheme != "https" && p.Scheme != "http") {
		return false
	}
	switch strings.ToLower(p.Hostname()) {
	case "www.thedailystar.net", "thedailystar.net", "images.thedailystar.net", "tds-images.thedailystar.net":
		return true
	}
	return false
}

// epImg is the address of a story's photo as the e-paper shows it: the
// site's own made w wide here; a photo from anywhere else as it is.
func EPImg(u string, w int) string {
	if !EPImgHost(u) {
		return u
	}
	return "/epaper/img?w=" + strconv.Itoa(w) + "&u=" + url.QueryEscape(u)
}

// cutRunes is s at most n characters long.
func CutRunes(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

func Atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' || n > 1e6 {
			return -1
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// neighbour returns the edition date step places from date in dates (newest
// first): 1 is the day before, -1 the day after; "" when there is none.
func Neighbour(dates []string, date string, step int) string {
	for i, d := range dates {
		if d == date {
			if j := i + step; j >= 0 && j < len(dates) {
				return dates[j]
			}
			return ""
		}
	}
	return ""
}

func First(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

func Last(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[len(s)-1]
}

// tagRe finds an HTML tag (a print plan's story text, from epbeta).
var tagRe = regexp.MustCompile(`<[^>]+>`)
