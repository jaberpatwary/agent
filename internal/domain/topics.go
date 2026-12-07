package domain

import (
	"net/http"
	"net/url"
	"strings"
)

// TopicsCookie keeps a reader's choice of categories ("পছন্দের বিষয়", made
// on the Bangla portal's /topics): their keys, comma-separated, in the
// reader's own browser. The Bangla portal and the English portal (/en)
// both show only the chosen categories' stories.
const TopicsCookie = "ds_topics"

// The other cookies of a reader's choice: the first visit's question
// answered or put aside, on each portal, and the English portal's own
// choice of its sections ("all": every story there).
const (
	TopicsAskedCookie   = "ds_topics_asked"
	TopicsEnCookie      = "ds_topics_en"
	TopicsEnAskedCookie = "ds_topics_en_asked"
)

// TopicOrder is every category a reader may choose, in the Bangla menu's
// order.
var TopicOrder = []string{"bangladesh", "international", "opinion", "sports", "business", "entertainment",
	"lifestyle", "technology", "literature", "education", "environment", "explainer", "analysis"}

// Entering tells whether a request comes into the site from outside it:
// its address typed or a bookmark (the browser's Sec-Fetch-Site: none),
// another site's link (cross-site, same-site); not from one of its own
// pages (same-origin: a link of its own, the choice just saved). A browser
// that does not say (plain http but localhost) is entering unless its
// Referer is a page of this site. The front pages ask for the categories
// first then.
func Entering(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "same-origin":
		return false
	case "none", "cross-site", "same-site":
		return true
	}
	ref := r.Header.Get("Referer")
	if ref == "" {
		return true
	}
	u, err := url.Parse(ref)
	return err != nil || u.Host != r.Host
}

// ParseTopics reads a choice: known categories only, each once, in
// TopicOrder.
func ParseTopics(raw string) []string {
	want := map[string]bool{}
	for _, k := range strings.Split(raw, ",") {
		want[strings.TrimSpace(k)] = true
	}
	var out []string
	for _, k := range TopicOrder {
		if want[k] {
			out = append(out, k)
		}
	}
	return out
}
