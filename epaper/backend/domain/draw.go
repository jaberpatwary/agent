package domain

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	endomain "bangla-news-aggregator/english/backend/domain"
)

// drawPages sets an edition's pages for the template: each page's stories in
// the boxes of the Star's page it is set like, the stories that go on to
// another page tied to the box they go on in ("SEE PAGE 2 COL 4" and "FROM
// PAGE 1"), and the pages grouped by supplement.
func DrawPages(date string, pages []EditionPage, byID map[string]endomain.Article) ([]DrawnPage, []PageGroup, int) {
	return DrawPagesWith(date, pages, byID, printPageByKey, false)
}

// drawPagesWith draws pages by the plans planOf finds; for the Daily Star
// edition (ds) every story's rest goes on in its group's continuation pages
// instead of the Star's own jumps.
func DrawPagesWith(date string, pages []EditionPage, byID map[string]endomain.Article, planOf func(string) (printPage, bool), ds bool) ([]DrawnPage, []PageGroup, int) {
	var drawn []DrawnPage
	var groups []PageGroup
	main := 0
	nth := map[string]int{}
	for _, p := range pages {
		d := DrawnPage{No: p.No, Name: PageName(p.Name), Group: p.Group, Key: p.Layout, Desk: p.Desk, Cont: p.Cont, Older: p.Older}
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
		for _, id := range p.Fillers {
			if a, ok := byID[id]; ok {
				d.Fillers = append(d.Fillers, a)
			}
		}
		// Whole stories take the big places on the page; a story still
		// waiting for its full text goes among the briefs at the foot.
		sort.SliceStable(d.Stories, func(i, j int) bool { return PrintWeight(d.Stories[i]) > PrintWeight(d.Stories[j]) })
		lp, ok := planOf(d.Key)
		if !ok {
			lp, d.Key = fallbackPage(len(d.Stories))
		}
		d.Title, d.W, d.H, d.Top = lp.Title, lp.W, lp.H, lp.Top
		if p.Title != "" {
			d.Title = p.Title
		}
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
		if ds {
			break // the Daily Star edition's stories go on in its continuation pages
		}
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
		if ds {
			dsPhotos(d)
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
			groups = append(groups, PageGroup{Key: d.Group, Label: label})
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
	if ds {
		dsContinue(drawn)
	}
	return drawn, groups, main
}

// dsContinue ties every story box of a group's pages (and its IN BRIEF
// column) to the group's continuation pages: what the box cannot hold goes
// on there, after "SEE PAGE"; each continuation page's box lists the boxes
// whose rest it may hold, in page order. (epaper.js pours the rests and sets
// the page and column each goes on in.)
func dsContinue(drawn []DrawnPage) {
	byGroup := map[string][]int{}
	var order []string
	for i, d := range drawn {
		if _, ok := byGroup[d.Group]; !ok {
			order = append(order, d.Group)
		}
		byGroup[d.Group] = append(byGroup[d.Group], i)
	}
	for _, g := range order {
		var conts []int
		for _, i := range byGroup[g] {
			if drawn[i].Cont {
				conts = append(conts, i)
			}
		}
		if len(conts) == 0 {
			continue
		}
		var items []flowItem
		for _, i := range byGroup[g] {
			if drawn[i].Cont {
				continue
			}
			for bi := range drawn[i].Boxes {
				b := &drawn[i].Boxes[bi]
				if !b.Has || (b.Kind != "story" && b.Kind != "brief") {
					continue
				}
				b.JumpKey = fmt.Sprintf("c%d-%d", drawn[i].No, bi)
				b.JumpPage, b.JumpCol = drawn[conts[0]].GNo, 1
				title := b.Story.Title
				if b.Kind == "brief" {
					title = "In brief"
				}
				items = append(items, flowItem{Key: b.JumpKey, Title: title, FromPage: drawn[i].GNo})
			}
		}
		flowGroup := g
		if flowGroup == "" {
			flowGroup = "Dhaka"
		}
		for _, i := range conts {
			for bi := range drawn[i].Boxes {
				if b := &drawn[i].Boxes[bi]; b.Kind == "flow" {
					b.Has, b.Flow, b.FlowGroup = true, items, flowGroup
				}
			}
		}
	}
}

// dsPhotos keeps the Daily Star edition's news photos from taking a story's
// text off the page: a photo box shows the photo of a story the page sets in
// a box with no picture of its own, and the story the box was given is set
// among the page's spares, whole; with no such story, the box keeps its
// story's photo and the story's text is set among the spares.
func dsPhotos(d *DrawnPage) {
	if d.Key == DSPhotosKey { // the photographs of stories other pages print
		return
	}
	shown := map[string]bool{}
	var unseen []endomain.Article
	for _, b := range d.Boxes {
		if !b.Has || b.Kind != "story" {
			continue
		}
		if len(b.Pics) > 0 && b.Story.ImageURL != "" {
			shown[b.Story.ID.String()] = true
		} else if b.Story.ImageURL != "" {
			unseen = append(unseen, b.Story)
		}
	}
	for bi := range d.Boxes {
		b := &d.Boxes[bi]
		if b.Kind != "photo" || !b.Has {
			continue
		}
		// One photograph over the plan's strip of them (the paper's three
		// pictures of one event), not one photo three times.
		if len(b.Pics) > 1 {
			x0, y0, x1, y1 := b.Pics[0][0], b.Pics[0][1], b.Pics[0][0]+b.Pics[0][2], b.Pics[0][1]+b.Pics[0][3]
			for _, q := range b.Pics[1:] {
				x0, y0 = min(x0, q[0]), min(y0, q[1])
				x1, y1 = max(x1, q[0]+q[2]), max(y1, q[1]+q[3])
			}
			b.Pics = [][4]int{{x0, y0, x1 - x0, y1 - y0}}
		}
		own := b.Story
		for len(unseen) > 0 && shown[unseen[0].ID.String()] {
			unseen = unseen[1:]
		}
		if len(unseen) > 0 {
			b.Story, unseen = unseen[0], unseen[1:]
			shown[b.Story.ID.String()] = true
			for j := range d.Boxes { // its own box is not given the photo again
				if d.Boxes[j].Kind == "story" && d.Boxes[j].Has && d.Boxes[j].Story.ID == b.Story.ID {
					d.Boxes[j].PhotoElsewhere = true
				}
			}
			d.Spares = append(d.Spares, own)
			continue
		}
		shown[own.ID.String()] = true
		text := own
		text.ImageURL = "" // its photo is in the box
		d.Spares = append(d.Spares, text)
	}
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
type DrawnPage struct {
	No      int
	GNo     int
	Name    string
	Group   string
	Stories []endomain.Article
	// The Star's page it is set like: its key, title ("NEWS"), size in the
	// paper's units, where the stories start under the folio, and the boxes.
	Key       string
	Title     string
	W, H, Top int
	Boxes     []drawnBox
	Spares    []endomain.Article // stories no box took, set under a story too short for its box
	// The Daily Star edition's: the desk it prints, a continuation page, a
	// page of the desk's older stories, the older stories the continuation
	// pages may print should they have room left.
	Desk    string
	Cont    bool
	Older   bool
	Fillers []endomain.Article
}

// pageGroup is the Dhaka Edition or a supplement, with its pages.
type PageGroup struct {
	Key, Label string
	Pages      []DrawnPage
}
