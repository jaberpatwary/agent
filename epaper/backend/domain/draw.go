package domain

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// drawPages sets an edition's pages for the template: each page's stories in
// the boxes of the Star's page it is set like, the stories that go on to
// another page tied to the box they go on in ("SEE PAGE 2 COL 4" and "FROM
// PAGE 1"), and the pages grouped by supplement.
func drawPages(date string, pages []EditionPage, byID map[string]Article) ([]drawnPage, []pageGroup, int) {
	var drawn []drawnPage
	var groups []pageGroup
	main := 0
	nth := map[string]int{}
	for _, p := range pages {
		d := drawnPage{No: p.No, Name: pageName(p.Name), Group: p.Group, Key: p.Layout}
		if d.Key == "" {
			n := p.Group + "/" + d.Name
			d.Key = keyForOld(date, p.Group, d.Name, nth[n])
			nth[n]++
		}
		for _, id := range p.Stories {
			if a, ok := byID[id]; ok {
				d.Stories = append(d.Stories, a)
			}
		}
		// Whole stories take the big places on the page; a story still
		// waiting for its full text goes among the briefs at the foot.
		sort.SliceStable(d.Stories, func(i, j int) bool { return printWeight(d.Stories[i]) > printWeight(d.Stories[j]) })
		lp, ok := printPageByKey(d.Key)
		if !ok {
			lp, d.Key = fallbackPage(len(d.Stories))
		}
		d.Title, d.W, d.H, d.Top = lp.Title, lp.W, lp.H, lp.Top
		d.Boxes, d.Spares = fillBoxes(lp, d.Stories)
		drawn = append(drawn, d)
	}
	// A story that goes on: its rest is set in the jump box the Star's plan
	// keeps for it on the later page.
	at := map[string]int{}
	for i, d := range drawn {
		at[d.Key] = i
	}
	for i := range drawn {
		for bi := range drawn[i].Boxes {
			b := &drawn[i].Boxes[bi]
			if len(b.to) != 2 || !b.Has || b.Kind != "story" || b.Story.Brief() {
				continue
			}
			k := drawn[i].Key[:strings.LastIndex(drawn[i].Key, "/")+1] + strconv.Itoa(b.to[0])
			j, ok := at[k]
			if !ok || b.to[1] >= len(drawn[j].Boxes) {
				continue
			}
			t := &drawn[j].Boxes[b.to[1]]
			if t.Kind != "jump" || t.Has {
				continue
			}
			b.JumpKey = fmt.Sprintf("j%d-%d", drawn[i].No, bi)
			t.JumpKey, t.Story, t.Has = b.JumpKey, b.Story, true
			b.JumpCol = gridCol(t.X)
			drawn[i].Boxes[bi].JumpPage = -(j + 1) // numbered below, once pages are grouped
			t.FromPage = -(i + 1)
		}
	}
	// No room on a page is left empty: a box kept for a story's rest that none
	// came to takes its own story; a photo box the paper set a story inside
	// (whose own photo sits beside that story, its top left bare) gives its
	// room to that story, its photo story joining the page's spares; a box no
	// story was left for gives its room to the boxes beside it.
	for i := range drawn {
		d := &drawn[i]
		for bi := range d.Boxes {
			o := &d.Boxes[bi]
			if o.Kind != "photo" || !o.Has {
				continue
			}
			for bj := range d.Boxes {
				b := &d.Boxes[bj]
				if bj == bi || !b.Has || (b.Kind != "story" && b.Kind != "jump") || b.W*b.H >= o.W*o.H {
					continue
				}
				w := min(b.X+b.W, o.X+o.W) - max(b.X, o.X)
				h := min(b.Y+b.H, o.Y+o.H) - max(b.Y, o.Y)
				if w > 0 && h > 0 && w*h*100 > b.W*b.H*85 {
					o.Has = false
					d.Spares = append(d.Spares, o.Story)
					break
				}
			}
		}
		var g []*geom
		for bi := range d.Boxes {
			b := &d.Boxes[bi]
			if b.Kind == "jump" && !b.Has && b.Alt != nil {
				b.Kind, b.Story, b.Has, b.Heads, b.Alt = "story", *b.Alt, true, 1, nil
			}
			if b.Has {
				g = append(g, &geom{X: &b.X, Y: &b.Y, W: &b.W, H: &b.H, Inner: b.Kind == "quote" || b.Kind == "strip"})
			}
		}
		if d.W > 0 {
			stretch(d.W, d.H, d.Top, g)
		}
		for bi := range d.Boxes {
			d.Boxes[bi].Cols = pageCols(d.Boxes[bi].W)
		}
	}
	for i := range drawn {
		d := &drawn[i]
		if len(groups) == 0 || groups[len(groups)-1].Key != d.Group {
			label := d.Group
			if label == "" {
				label = "Dhaka Edition"
			}
			groups = append(groups, pageGroup{Key: d.Group, Label: label})
		}
		g := &groups[len(groups)-1]
		d.GNo = len(g.Pages) + 1 // a supplement numbers its pages from 1
		if d.Group == "" {
			main++
		}
		g.Pages = append(g.Pages, *d)
	}
	for i := range drawn {
		for bi := range drawn[i].Boxes {
			b := &drawn[i].Boxes[bi]
			if b.JumpPage < 0 {
				b.JumpPage = drawn[-b.JumpPage-1].GNo
			}
			if b.FromPage < 0 {
				b.FromPage = drawn[-b.FromPage-1].GNo
			}
		}
	}
	return drawn, groups, main
}

// fallbackPage is a plan for a page none fits: a news page of the Star's
// with room for its stories.
func fallbackPage(n int) (printPage, string) {
	var best printPage
	key := ""
	for _, d := range allPrintDays() {
		for ei, e := range d.Eds {
			if e.Name != "Dhaka Edition" {
				continue
			}
			for _, p := range e.Pages {
				if p.Title == "NEWS" && (key == "" || (p.capacity() >= n && (best.capacity() < n || p.capacity() < best.capacity()))) {
					best, key = p, layoutKey(d, ei, p.No)
				}
			}
		}
	}
	return best, key
}

// drawnPage is a printed page with its stories, for the template. GNo is its
// number within its supplement (the Dhaka Edition's pages and each
// supplement's are numbered from 1, as in print); No is its place in the
// whole edition, used in links.
type drawnPage struct {
	No      int
	GNo     int
	Name    string
	Group   string
	Stories []Article
	// The Star's page it is set like: its key, title ("NEWS"), size in the
	// paper's units, where the stories start under the folio, and the boxes.
	Key       string
	Title     string
	W, H, Top int
	Boxes     []drawnBox
	Spares    []Article // stories no box took, set under a story too short for its box
}

// pageGroup is the Dhaka Edition or a supplement, with its pages.
type pageGroup struct {
	Key, Label string
	Pages      []drawnPage
}

// neighbour returns the edition date step places from date in dates (newest
// first): 1 is the day before, -1 the day after; "" when there is none.
func neighbour(dates []string, date string, step int) string {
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

func first(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

func last(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[len(s)-1]
}
