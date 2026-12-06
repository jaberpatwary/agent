package domain

import "strings"

// TopicsCookie keeps a reader's choice of categories ("পছন্দের বিষয়", made
// on the Bangla portal's /topics): their keys, comma-separated, in the
// reader's own browser. The Bangla portal and the English portal (/en)
// both show only the chosen categories' stories.
const TopicsCookie = "ds_topics"

// TopicOrder is every category a reader may choose, in the Bangla menu's
// order.
var TopicOrder = []string{"bangladesh", "international", "opinion", "sports", "business", "entertainment",
	"lifestyle", "technology", "literature", "education", "environment", "explainer", "analysis"}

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
