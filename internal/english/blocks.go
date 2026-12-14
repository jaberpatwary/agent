package english

import (
	"fmt"
	"html"
	"html/template"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// BlockSpec is one block of a page (blocks_gen.go, made from The Daily
// Star's English pages by cmd/_gen_en).
type BlockSpec struct {
	Key    string
	Title  string
	Layout int
	Cards  int
}

// Block is a block filled with stories.
type Block struct {
	Key   string
	Title string
	Href  string
	S     []Article
	Cols  []Column // a block of columns (layout 35): each column's title, the first one's being Title
}

// Column is the title of a column in a block of columns.
type Column struct{ Title, Href string }

type used map[string]bool

func (u used) take(pool []Article, n int, ok func(Article) bool) []Article {
	var out []Article
	for _, a := range pool {
		if len(out) >= n {
			break
		}
		id := a.ID.String()
		if !u[id] && ok(a) {
			u[id] = true
			out = append(out, a)
		}
	}
	return out
}

// fillHome fills the front page: the opening block with the newest news,
// Spotlight with the next photo stories, the four columns with Opinion,
// Business, Sports and Entertainment, Feature with lifestyle and culture,
// In Case You Missed It with the rest.
func fillHome(specs []BlockSpec, all []Article) []Block { return fillHomeFor(specs, all, nil) }

// fillHomeFor fills the front page for a reader's choice (topics; none for
// every story, all being the choice's stories, each chosen section's in
// turn: site.homePool). The block of four columns (layout 35) has a section
// in each column, under its name and with its own stories: on The Daily
// Star, Opinion, Business, Sports and Entertainment; with a choice, the
// chosen sections, in the choice's order, right under the opening block,
// as the Bangla front page's top columns are its chosen categories. With
// fewer than four chosen, their sub-sections (Cricket, Football) take the
// other columns; with more, each of the others has a block of its own under
// its name after them. Feature, when the choice has no stories of its own
// left, is given to the chosen sections in turn, under one of their
// sub-sections' names; the untitled blocks take opinion too when the choice
// has nothing else. No title is on the page twice: a place no title is left
// for is left out (In Case You Missed It takes the stories).
func fillHomeFor(specs []BlockSpec, all []Article, topics []*homeTopic) []Block {
	u := used{}
	titles := map[string]bool{}
	var out []Block
	next := 0
	pick := func() *homeTopic {
		for _, t := range topics {
			if !t.named {
				return t
			}
		}
		t := topics[next%len(topics)]
		next++
		return t
	}
	for i, sp := range specs {
		if i == 1 && len(topics) > 0 {
			if cols, ok := columnSpec(specs); ok {
				if b, ok := columnBlock(cols, titles, choiceColumns(u, all, topics, titles)); ok {
					out = append(out, b)
				}
			}
			for _, t := range topics {
				if !t.named && !titles[t.title] {
					t.named = true
					if s := u.take(all, t.own.Cards, t.ok); len(s) > 0 {
						titles[t.title] = true
						out = append(out, Block{Key: t.own.Key, Title: t.title, Href: t.href, S: s})
					}
				}
			}
		}
		if sp.Layout == columnsLayout {
			if len(topics) == 0 { // (with a choice: above)
				if b, ok := columnBlock(sp, titles, plainColumns(u, all, titles)); ok {
					out = append(out, b)
				}
			}
			continue
		}
		var s []Article
		title, href := sp.Title, "/en/todays-news"
		switch strings.ToLower(sp.Title) {
		case "feature":
			s, href = u.take(all, sp.Cards, func(a Article) bool { return a.Section == "lifestyle" || a.Section == "culture" }), "/en/culture"
		default:
			s = u.take(all, sp.Cards, notOpinion)
			if len(s) == 0 && len(topics) > 0 {
				s = u.take(all, sp.Cards, func(Article) bool { return true })
			}
		}
		if len(s) == 0 && sp.Title != "" {
			for tries := 0; tries < len(topics) && len(s) == 0; tries++ {
				title, href, s = pick().block(u, all, sp.Cards, titles)
			}
		}
		if len(s) == 0 {
			continue
		}
		titles[title] = true
		out = append(out, Block{Key: sp.Key, Title: title, Href: href, S: s})
	}
	return out
}

// columnsLayout is the front page's block of four columns, each a section
// of its own on The Daily Star.
const columnsLayout = 35

// columnSpec is the front page's block of columns.
func columnSpec(specs []BlockSpec) (BlockSpec, bool) {
	for _, sp := range specs {
		if sp.Layout == columnsLayout {
			return sp, true
		}
	}
	return BlockSpec{}, false
}

// columnBlock fills a block of four columns one column at a time: next
// gives each its title and stories (none when none are left). A short
// column is padded with empty places (at gives none for them), so that the
// next column's stories are in that column's places.
func columnBlock(sp BlockSpec, titles map[string]bool, next func(n int) (string, string, []Article)) (Block, bool) {
	const cols = 4
	per := sp.Cards / cols
	b := Block{Key: sp.Key}
	for len(b.Cols) < cols {
		title, href, s := next(per)
		if len(s) == 0 {
			break
		}
		if title != "" {
			titles[title] = true
		}
		b.Cols = append(b.Cols, Column{Title: title, Href: href})
		b.S = append(b.S, s...)
		for len(b.S) < len(b.Cols)*per {
			b.S = append(b.S, Article{})
		}
	}
	if len(b.Cols) == 0 {
		return Block{}, false
	}
	b.Title, b.Href = b.Cols[0].Title, b.Cols[0].Href
	return b, true
}

// entertainment is what The Daily Star's Entertainment column shows here.
var entertainment = scope{keys: []string{"entertainment"}, pairs: topicPairs["entertainment"]}

// dsColumns are the four columns of The Daily Star's front page.
var dsColumns = []homeSub{
	{"Opinion", "/en/opinion", func(a Article) bool { return a.Section == "opinion" }},
	{"Business", "/en/business", func(a Article) bool { return a.Section == "business" }},
	{"Sports", "/en/sports", func(a Article) bool { return a.Section == "sports" }},
	{"Entertainment", "/en/culture/entertainment", func(a Article) bool { return entertainment.allows(a.Section, a.Sub) }},
}

// plainColumns gives the columns, with no choice, to The Daily Star's.
func plainColumns(u used, all []Article, titles map[string]bool) func(int) (string, string, []Article) {
	i := 0
	return func(n int) (string, string, []Article) {
		for i < len(dsColumns) {
			c := dsColumns[i]
			i++
			if titles[c.title] {
				continue
			}
			if s := u.take(all, n, c.ok); len(s) > 0 {
				return c.title, c.href, s
			}
		}
		return "", "", nil
	}
}

// choiceColumns gives the columns to a choice: each chosen section under
// its name, in the choice's order; then their sub-sections, the sections
// in turn; then more of the choice, untitled, as the column to its left
// going on.
func choiceColumns(u used, all []Article, topics []*homeTopic, titles map[string]bool) func(int) (string, string, []Article) {
	next, turn := 0, 0
	return func(n int) (string, string, []Article) {
		for next < len(topics) {
			t := topics[next]
			next++
			if t.named || titles[t.title] {
				continue
			}
			t.named = true
			if s := u.take(all, n, t.ok); len(s) > 0 {
				return t.title, t.href, s
			}
		}
		for tries := 0; tries < len(topics); tries++ {
			t := topics[turn%len(topics)]
			turn++
			if title, href, s := t.block(u, all, n, titles); len(s) > 0 {
				return title, href, s
			}
		}
		return "", "", u.take(all, n, func(Article) bool { return true })
	}
}

// homeTopic is a chosen section giving the front page a column or a block:
// under its own name first, then under its sub-sections' (each with a
// story of its own at least), never under a title the page has already.
type homeTopic struct {
	title, href string
	ok          func(Article) bool
	subs        []homeSub
	named       bool      // a column or block has its name
	own         BlockSpec // its block when no column is left for it
}

// sectionBlock is a chosen section's own block on the front page: its
// page's opening block, where that is drawn with a title, else News's.
func sectionBlock(section string) BlockSpec {
	switch section {
	case "news", "opinion", "business", "sports", "culture":
		if b := pageBlocks[section]; len(b) > 0 {
			return b[0]
		}
	}
	return pageBlocks["news"][0]
}

type homeSub struct {
	title, href string
	ok          func(Article) bool
}

func (t *homeTopic) block(u used, all []Article, n int, titles map[string]bool) (string, string, []Article) {
	if !t.named {
		t.named = true
		if !titles[t.title] {
			if s := u.take(all, n, t.ok); len(s) > 0 {
				return t.title, t.href, s
			}
		}
	}
	for len(t.subs) > 0 {
		sub := t.subs[0]
		t.subs = t.subs[1:]
		if titles[sub.title] {
			continue
		}
		if s := u.take(all, n, sub.ok); len(s) > 0 {
			return sub.title, sub.href, s
		}
	}
	return "", "", nil
}

// homeTopics are a reader's choice as the front page's blocks take it: the
// sections chosen here, or the Bangla categories chosen there. A Bangla
// category's sub-sections are the English places it stands for (World;
// for a whole section, that section's: Cricket, Football).
func (sc scope) homeTopics() []*homeTopic {
	var out []*homeTopic
	for _, k := range sc.keys {
		if sc.here {
			sec, ok := findSection(k)
			if !ok {
				continue
			}
			key := k
			t := &homeTopic{title: sec.Label, href: "/en/" + key, ok: func(a Article) bool { return a.Section == key }, own: sectionBlock(key)}
			t.subs = sectionSubs(sec)
			out = append(out, t)
			continue
		}
		ps := topicPairs[k]
		if len(ps) == 0 {
			continue
		}
		href := "/en/" + ps[0].section
		if len(ps) == 1 && ps[0].sub != "" {
			href += "/" + ps[0].sub
		}
		one := scope{keys: []string{k}, pairs: ps}
		t := &homeTopic{title: topicTitles[k], href: href, ok: func(a Article) bool { return one.allows(a.Section, a.Sub) }, own: sectionBlock(ps[0].section)}
		for _, p := range ps {
			sec, ok := findSection(p.section)
			if !ok {
				continue
			}
			if p.sub == "" {
				t.subs = append(t.subs, sectionSubs(sec)...)
				continue
			}
			section, sub := p.section, p.sub
			t.subs = append(t.subs, homeSub{subLabel(section, sub), "/en/" + section + "/" + sub, func(a Article) bool { return a.Section == section && a.Sub == sub }})
		}
		out = append(out, t)
	}
	return out
}

// sectionSubs are a section's sub-sections as the front page names them.
func sectionSubs(sec Section) []homeSub {
	var out []homeSub
	for _, b := range sec.Subs {
		key, sub := sec.Key, b.Key
		out = append(out, homeSub{b.Label, "/en/" + key + "/" + sub, func(a Article) bool { return a.Section == key && a.Sub == sub }})
	}
	return out
}

// fillSection fills a section page: a block titled with the section (or
// untitled) takes its newest stories, each sub-section block takes its own
// sub-section's, and a block nothing fits is left out.
func fillSection(specs []BlockSpec, pool []Article, title, href string, sec Section, whole bool) []Block {
	u := used{}
	var out []Block
	for i, sp := range specs {
		t := strings.ToLower(sp.Title)
		var s []Article
		blockTitle, blockHref := sp.Title, href
		sub, isSub := blockSubs[t]
		switch {
		case i == 0 && (whole || t == "" || t == strings.ToLower(sec.Label) || !isSub):
			s = u.take(pool, sp.Cards, func(Article) bool { return true })
			if t != "" {
				blockTitle = title
			}
		case isSub:
			s = u.take(pool, sp.Cards, func(a Article) bool { return a.Sub == sub })
			blockHref = "/en/" + sec.Key + "/" + sub
		default:
			s = u.take(pool, sp.Cards, func(Article) bool { return true })
		}
		if len(s) == 0 {
			continue
		}
		out = append(out, Block{Key: sp.Key, Title: blockTitle, Href: blockHref, S: s})
	}
	return out
}

func unusedStories(pool []Article, blocks []Block) []Article {
	shown := map[string]bool{}
	for _, b := range blocks {
		for _, a := range b.S {
			shown[a.ID.String()] = true
		}
	}
	var out []Article
	for _, a := range pool {
		if !shown[a.ID.String()] {
			out = append(out, a)
		}
	}
	return out
}

func part(list []Article, from, to int) []Article {
	if to > len(list) {
		to = len(list)
	}
	if from >= to {
		return nil
	}
	return list[from:to]
}

// --- template helpers -----------------------------------------------------------

var tagStrip = regexp.MustCompile(`<[^>]*>`)

func funcs() template.FuncMap {
	return template.FuncMap{
		"dict": func(kv ...any) map[string]any {
			m := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				m[fmt.Sprint(kv[i])] = kv[i+1]
			}
			return m
		},
		"at": func(list []Article, i int) *Article {
			if i < 0 || i >= len(list) || list[i].ID == uuid.Nil { // (an empty place: columnBlock)
				return nil
			}
			return &list[i]
		},
		"col": func(cols []Column, i int) *Column {
			if i < 0 || i >= len(cols) || cols[i].Title == "" {
				return nil
			}
			return &cols[i]
		},
		"part":   part,
		"fields": strings.Fields,
		"add":    func(a, b int) int { return a + b },
		"sub":    func(a, b int) int { return a - b },
		"seq": func(n int) []int {
			s := make([]int, n)
			for i := range s {
				s[i] = i + 1
			}
			return s
		},
		"safeHTML":     func(s string) template.HTML { return template.HTML(s) },
		"plain":        func(s string) string { return strings.Join(strings.Fields(tagStrip.ReplaceAllString(s, " ")), " ") },
		"enToday":      func() string { return time.Now().In(dhaka).Format("Monday, January 2, 2006") },
		"year":         func() int { return time.Now().In(dhaka).Year() },
		"enAgo":        enAgo,
		"enDate":       func(t time.Time) string { return t.In(dhaka).Format("2 January 2006") },
		"enDateTime":   func(t time.Time) string { return t.In(dhaka).Format("2 January 2006, 15:04") },
		"iso":          func(t time.Time) string { return t.In(dhaka).Format(time.RFC3339) },
		"sectionLabel": sectionLabel,
		"subLabel":     subLabel,
		"upper":        strings.ToUpper,
		"printDate":    func(t time.Time) string { return strings.ToUpper(t.In(dhaka).Format("Monday, January 2, 2006")) },
		"epURL":        epaperURL,
		"dayParam":     func(d string) string { t, _ := time.Parse("2006-01-02", d); return t.Format("02/01/2006") },
		"dayLabel":     func(d string) string { t, _ := time.Parse("2006-01-02", d); return t.Format("2 Jan 2006") },
		"withPull":     withPull,
		"paperDate":    func(t time.Time) string { return paperDate(t.In(dhaka)) },
		"hijri":        func(t time.Time) string { return hijriDate(t.In(dhaka)) },
		"volNo":        func(t time.Time) string { return volNo(t.In(dhaka)) },
		"jumpHead":     jumpHead,
		"folioName":    folioName,
		"caption":      caption,
		"deckOf":       deckOf,
		"pagesLine":    pagesLine,
		"lower":        strings.ToLower,
		"teasers":      frontTeasers,
		"bizTeaser":    bizTeaser,
	}
}

var (
	paraRe      = regexp.MustCompile(`(?is)<p\b[^>]*>.*?</p>`)
	sentenceEnd = regexp.MustCompile(`[.!?]["”’']?\s+`)
	abbrevs     = map[string]bool{"Mr.": true, "Mrs.": true, "Ms.": true, "Dr.": true, "Prof.": true, "St.": true, "Gen.": true,
		"Lt.": true, "Col.": true, "Maj.": true, "Capt.": true, "Md.": true, "No.": true, "Jr.": true, "Sr.": true, "Rev.": true, "Govt.": true}
)

// withPull sets a pull quote into a long story as The Daily Star's printed
// pages do: a sentence from further down the story, in bold between rules,
// after the second paragraph. A short story is left as it is.
func withPull(content string) template.HTML {
	paras := paraRe.FindAllStringIndex(content, -1)
	if len(paras) < 5 {
		return template.HTML(content)
	}
	q := pullSentence(content, paras[2:])
	if q == "" {
		return template.HTML(content)
	}
	at := paras[1][1]
	return template.HTML(content[:at] + `<blockquote class="np-pull">` + template.HTMLEscapeString(q) + `</blockquote>` + content[at:])
}

// pullSentence picks the quote: the first sentence of 10 to 28 words that
// quotes someone, else the first one of that length.
func pullSentence(content string, paras [][]int) string {
	first := ""
	for _, p := range paras {
		text := html.UnescapeString(strings.Join(strings.Fields(tagStrip.ReplaceAllString(content[p[0]:p[1]], " ")), " "))
		for _, s := range sentences(text) {
			n := len(strings.Fields(s))
			if n < 10 || n > 28 {
				continue
			}
			if r, _ := utf8.DecodeRuneInString(s); !unicode.IsUpper(r) && !strings.ContainsRune("\"“‘'", r) {
				continue
			}
			if strings.ContainsAny(s, "\"“”") {
				return s
			}
			if first == "" {
				first = s
			}
		}
	}
	return first
}

// sentences splits text at a full stop, question or exclamation mark that is
// followed by a capital or a quote mark, and not after a title such as "Dr.".
func sentences(text string) []string {
	var out []string
	start := 0
	for _, m := range sentenceEnd.FindAllStringIndex(text, -1) {
		if m[1] < len(text) {
			if r, _ := utf8.DecodeRuneInString(text[m[1]:]); !unicode.IsUpper(r) && !strings.ContainsRune("\"“‘'", r) {
				continue
			}
		}
		if w := strings.Fields(text[start:m[1]]); len(w) > 0 && abbrevs[w[len(w)-1]] {
			continue
		}
		out = append(out, strings.TrimSpace(text[start:m[1]]))
		start = m[1]
	}
	if s := strings.TrimSpace(text[start:]); s != "" {
		out = append(out, s)
	}
	return out
}

// enAgo is The Daily Star's card time: "26 MIN(S)", "2 HOUR(s)", else the date.
func enAgo(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "1 MIN(S)"
	case d < time.Hour:
		return fmt.Sprintf("%d MIN(S)", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d HOUR(s)", int(d.Hours()))
	}
	return t.In(dhaka).Format("2 January 2006")
}
