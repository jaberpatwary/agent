package domain

import (
	"encoding/json"
	"sort"
	"strings"
)

// A local copy of the portal shows the hosted site's e-paper: the hosted
// site hands out each edition with its stories and the Star's page plans it
// is set on (/epaper/export), and a copy started with EN_MIRROR=<the hosted
// site's address> takes the last week's editions from it every 20 minutes
// instead of laying out its own; its own templates, styles and scripts draw
// them. The stories are those the e-paper already shows to anyone.

// edExport is one edition as /epaper/export hands it out.
type edExport struct {
	Date     string          `json:"date"`
	Layout   int             `json:"layout"`
	Pages    json.RawMessage `json:"pages"`
	Articles []Article       `json:"articles"`
	Plans    []PrintPlan     `json:"plans"`  // the Star's page plans its pages are set on
	Dates    []string        `json:"dates"`  // the editions there are, newest first
	Ticker   []Article       `json:"ticker"` // the e-paper's breaking news, as the hosted site runs it
}

// planDays are the dates of the Star's papers an edition's pages are set on.
func planDays(pages []EditionPage) []string {
	seen := map[string]bool{}
	for _, p := range pages {
		if d, _, ok := strings.Cut(p.Layout, "/"); ok {
			seen[d] = true
		}
	}
	out := make([]string, 0, len(seen))
	for d := range seen {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}
