package usecase

import (
	"strings"

	"github.com/google/uuid"

	"bangla-news-aggregator/english/backend/domain"
	"bangla-news-aggregator/english/backend/repository"
)

// BlockSpec is one block of a page (blocks_gen.go, made from The Daily
// Star's English pages by english/backend/cmd/gen).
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
	S     []domain.Article
}

type used map[string]bool

func (u used) take(pool []domain.Article, n int, ok func(domain.Article) bool) []domain.Article {
	var out []domain.Article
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
// Spotlight with the next photo stories, Opinion with opinion, Feature with
// lifestyle and culture, In Case You Missed It with the rest.
func fillHome(specs []BlockSpec, all []domain.Article) []Block {
	u := used{}
	var out []Block
	for _, sp := range specs {
		var s []domain.Article
		href := "/en/todays-news"
		switch strings.ToLower(sp.Title) {
		case "":
			s = u.take(all, sp.Cards, domain.NotOpinion)
		case "opinion":
			s, href = u.take(all, sp.Cards, func(a domain.Article) bool { return a.Section == "opinion" }), "/en/opinion"
		case "feature":
			s, href = u.take(all, sp.Cards, func(a domain.Article) bool { return a.Section == "lifestyle" || a.Section == "culture" }), "/en/culture"
		default:
			s = u.take(all, sp.Cards, domain.NotOpinion)
		}
		if len(s) == 0 {
			continue
		}
		out = append(out, Block{Key: sp.Key, Title: sp.Title, Href: href, S: s})
	}
	return out
}

// fillSection fills a section page: a block titled with the section (or
// untitled) takes its newest stories, each sub-section block takes its own
// sub-section's, and a block nothing fits is left out.
func fillSection(specs []BlockSpec, pool []domain.Article, title, href string, sec domain.Section, whole bool) []Block {
	u := used{}
	var out []Block
	for i, sp := range specs {
		t := strings.ToLower(sp.Title)
		var s []domain.Article
		blockTitle, blockHref := sp.Title, href
		sub, isSub := domain.BlockSubs[t]
		switch {
		case i == 0 && (whole || t == "" || t == strings.ToLower(sec.Label) || !isSub):
			s = u.take(pool, sp.Cards, func(domain.Article) bool { return true })
			if t != "" {
				blockTitle = title
			}
		case isSub:
			s = u.take(pool, sp.Cards, func(a domain.Article) bool { return a.Sub == sub })
			blockHref = "/en/" + sec.Key + "/" + sub
		default:
			s = u.take(pool, sp.Cards, func(domain.Article) bool { return true })
		}
		if len(s) == 0 {
			continue
		}
		out = append(out, Block{Key: sp.Key, Title: blockTitle, Href: blockHref, S: s})
	}
	return out
}

func unusedStories(pool []domain.Article, blocks []Block) []domain.Article {
	shown := map[string]bool{}
	for _, b := range blocks {
		for _, a := range b.S {
			shown[a.ID.String()] = true
		}
	}
	var out []domain.Article
	for _, a := range pool {
		if !shown[a.ID.String()] {
			out = append(out, a)
		}
	}
	return out
}

func part(list []domain.Article, from, to int) []domain.Article {
	if to > len(list) {
		to = len(list)
	}
	if from >= to {
		return nil
	}
	return list[from:to]
}

// Portal assembles the English portal's pages from the stories kept: the
// front page and each section's blocks, Today's News, search and a story
// with its related stories.
type Portal struct{ repo repository.ArticleRepository }

// NewPortal is the portal's pages over the stories table.
func NewPortal(repo repository.ArticleRepository) *Portal { return &Portal{repo: repo} }

// Latest is the newest stories (the header's news).
func (p *Portal) Latest(n int) []domain.Article { return p.repo.Latest(n) }

// Home is the front page's blocks; none when the portal has no stories yet.
func (p *Portal) Home() []Block {
	all := p.repo.Latest(200)
	if len(all) == 0 {
		return nil
	}
	return fillHome(pageBlocks["home"], all)
}

// SectionPage is one page of a section or sub-section.
type SectionPage struct {
	Title, Href string
	Blocks      []Block          // the first page's blocks
	List        []domain.Article // the stories after them, 20 a page
	HasMore     bool
	Empty       bool
}

// Section is a section's (or a sub-section's) page n: its blocks, then the
// rest of its stories, 20 a page.
func (p *Portal) Section(sec domain.Section, sub domain.Sub, page int) SectionPage {
	pool := p.repo.BySection(sec.Key, sub.Key, 300)
	out := SectionPage{Title: sec.Label, Href: "/en/" + sec.Key}
	if sub.Key != "" {
		out.Title, out.Href = sub.Label, out.Href+"/"+sub.Key
	}
	specs, own := pageBlocks[sec.Key]
	if sub.Key != "" || !own {
		specs = pageBlocks["sub"]
	}
	blocks := fillSection(specs, pool, out.Title, out.Href, sec, sub.Key != "" || !own)
	rest := unusedStories(pool, blocks)
	out.List = part(rest, (page-1)*20, page*20)
	if page == 1 {
		out.Blocks = blocks
	}
	out.HasMore, out.Empty = len(rest) > page*20, len(pool) == 0
	return out
}

// Todays is page n of Today's News (20 a page) and whether more follow.
func (p *Portal) Todays(page int) ([]domain.Article, bool) {
	list, total := p.repo.Page((page-1)*20, 20)
	return list, int64(page*20) < total
}

// Search is page n of the stories whose headline or summary has the words
// (10 a page), the number found and the pages there are (10 at most).
func (p *Portal) Search(query string, page int) ([]domain.Article, int64, int) {
	if query == "" {
		return nil, 0, 0
	}
	list, total := p.repo.Search(strings.ToLower(query), (page-1)*10, 10)
	pages := int((total + 9) / 10)
	if pages > 10 {
		pages = 10
	}
	return list, total, pages
}

// Story is a story with five related ones (its section's) and five others.
func (p *Portal) Story(id uuid.UUID) (a domain.Article, related, picks []domain.Article, err error) {
	if a, err = p.repo.ByID(id); err != nil {
		return a, nil, nil, err
	}
	return a, p.repo.Related(a, 5), p.repo.Others(a.ID, 5), nil
}
