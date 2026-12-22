package english

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"bangla-news-aggregator/internal/ai"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Step 5: the AI night editor. Before the edition is laid out, an AI editor
// (the portal's AI gateway: Gemini, then Groq, Cohere, Cloudflare, whichever
// answers) does what the rules cannot: it puts each story whose desk the
// rules only guessed on its desk (city, district, national, world), and
// chooses tomorrow's front page, the lead first, and the back page from the
// day's most counted stories. After the layout it reads the pages and notes
// what an editor would fix: the same news twice, a story on the wrong page,
// what is not news. Its work is kept (ds_editor_notes), so laying the
// edition out again asks it nothing; with no answer from the AI the edition
// is laid out by the rules alone. DS_AI_EDITOR=false turns it off.

// DSEditorNote is the AI editor's work on one edition.
type DSEditorNote struct {
	Date      string `gorm:"primaryKey;size:10"`
	Model     string `gorm:"size:120"`  // who answered: provider/model
	Front     string `gorm:"type:text"` // JSON: story ids, the lead first
	Back      string `gorm:"type:text"`
	Desks     string `gorm:"type:text"` // JSON: story id -> the desk it set
	Issues    string `gorm:"type:text"` // JSON: []dsIssue
	Reviewed  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (DSEditorNote) TableName() string { return "ds_editor_notes" }

// dsIssue is a problem the AI editor found on a page.
type dsIssue struct {
	Page  int    `json:"page"`
	Story string `json:"story"` // its headline
	Kind  string `json:"kind"`  // duplicate, wrong-page, not-news, other
	Note  string `json:"note"`
}

// dsPicks are the AI editor's front and back pages, story ids in order.
type dsPicks struct {
	Front, Back []string
}

// aiRunner is the AI gateway (ai.Gateway), or a stand-in in tests.
type aiRunner interface {
	Run(ctx context.Context, req ai.GatewayRequest) (ai.Result, []ai.Result)
}

type dsEditor struct {
	db *gorm.DB
	ai aiRunner
}

// ask asks the AI for a JSON answer and reads it into v; it returns who
// answered.
func (e *dsEditor) ask(ctx context.Context, system, user string, maxTokens int, v any) (string, error) {
	if e == nil || e.ai == nil {
		return "", errors.New("no AI editor")
	}
	res, _ := e.ai.Run(ctx, ai.GatewayRequest{Task: "review", System: system, User: user, MaxTokens: maxTokens, JSON: true})
	if res.Err != nil {
		return "", res.Err
	}
	if err := aiJSON(res.Text, v); err != nil {
		return "", fmt.Errorf("%s/%s: %w", res.Provider, res.Model, err)
	}
	return res.Provider + "/" + res.Model, nil
}

// aiJSON reads the JSON object in a model's answer (which may come in a
// code fence, or with words around it).
func aiJSON(text string, v any) error {
	i, j := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if i < 0 || j <= i {
		return errors.New("no JSON in the answer")
	}
	return json.Unmarshal([]byte(text[i:j+1]), v)
}

// clip shortens a text to about n characters, at a word.
func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= n {
		return s
	}
	if k := strings.LastIndex(s[:n], " "); k > n/2 {
		return s[:k] + "…"
	}
	return s[:n] + "…"
}

const dsDeskPrompt = `You are the night news editor of The Daily Star, Bangladesh's leading English daily. For each story below, decide which desk's page prints it in tomorrow's paper:
- national: news of Bangladesh as a whole: government, politics and parties, elections, the courts, the economy, education, health policy, national institutions; also when it happened in Dhaka.
- city: life in Dhaka city itself: its neighbourhoods, the city corporations (DNCC, DSCC), traffic, utilities, fires, crimes and accidents in Dhaka, its people and markets.
- district: news from Bangladesh outside Dhaka city: other districts, upazilas and villages, Chattogram, Rajshahi, Sylhet, Khulna and the rest.
- world: news of other countries.
Answer with JSON only, in this form: {"desks": {"1": "city", "2": "district"}}, giving every story's number one of: national, city, district, world.`

// fixDesks puts the day's stories whose desk the rules only guessed on
// their desk, as the AI editor reads them. It sets the stories' desks (in
// stories, and kept) and returns those it moved ("national>city"), and who
// answered.
func (e *dsEditor) fixDesks(ctx context.Context, stories []DSStory) (map[string]string, string, error) {
	var idx []int
	for i, s := range stories {
		if !s.DeskSure && s.DeskAI == "" && dsNews[s.Desk] {
			idx = append(idx, i)
		}
	}
	moved, model := map[string]string{}, ""
	for start := 0; start < len(idx); start += 60 {
		part := idx[start:min(start+60, len(idx))]
		var b strings.Builder
		for k, i := range part {
			s := stories[i]
			fmt.Fprintf(&b, "%d. [%s] %s — %s", k+1, s.Path, s.Title, clip(s.Lede, 260))
			if s.Byline != "" {
				fmt.Fprintf(&b, " (by %s)", strings.ReplaceAll(s.Byline, " | ", ", "))
			}
			b.WriteString("\n")
		}
		var ans struct {
			Desks map[string]string `json:"desks"`
		}
		who, err := e.ask(ctx, dsDeskPrompt, b.String(), 2500, &ans)
		if err != nil {
			return moved, model, err
		}
		model = who
		for k, i := range part {
			d := strings.ToLower(strings.TrimSpace(ans.Desks[strconv.Itoa(k+1)]))
			if !dsNews[d] {
				continue
			}
			s := &stories[i]
			if d != s.Desk {
				moved[s.ID.String()] = s.Desk + ">" + d // from the rules' desk to the editor's
			}
			s.Desk, s.DeskSure, s.DeskAI = d, true, d
			if e.db != nil {
				e.db.Model(&DSStory{}).Where("id = ?", s.ID).Updates(map[string]any{"desk": d, "desk_sure": true, "desk_ai": d})
			}
		}
	}
	return moved, model, nil
}

const dsFrontPrompt = `You are the night editor of The Daily Star, Bangladesh's leading English daily, choosing tomorrow's front page and back page. From the candidate stories below choose %d for the front page, the most important first: the first is the lead, the day's biggest story. Then choose %d other stories for the back page: news and human-interest stories (no sport or business: they have their own pages). Weigh what matters most to readers in Bangladesh: national significance and public interest, exclusives and investigations by The Daily Star's own reporters, world news that touches Bangladesh; one big sports result or business story can make the front. The site's home page placing (1 is the top) and "Editor's Pick" show how the site's own editors rated them. Never take two stories about the same event.
Answer with JSON only, in this form: {"front": [3, 1, 7], "back": [2, 9]}, the stories' numbers, the lead first.`

// dsFrontDesks are the desks the front and back pages take stories from.
var dsFrontDesks = map[string]bool{deskNational: true, deskCity: true, deskDistrict: true, deskWorld: true,
	deskBusiness: true, deskSports: true, deskTech: true}

// chooseFront has the AI editor choose the front page (nFront stories, the
// lead first) and the back page (nBack) from the day's most counted
// stories.
func (e *dsEditor) chooseFront(ctx context.Context, stories []DSStory, ranks map[string]DSRank, nFront, nBack int) (dsPicks, string, error) {
	var cands []DSStory
	for _, s := range stories {
		if dsFrontDesks[s.Desk] && s.Chars > 0 {
			s.score = dsScore(s, ranks)
			cands = append(cands, s)
		}
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score > cands[j].score
		}
		return cands[i].Chars > cands[j].Chars
	})
	if len(cands) > 36 {
		cands = cands[:36]
	}
	if len(cands) == 0 || nFront <= 0 {
		return dsPicks{}, "", errors.New("no candidates")
	}
	var b strings.Builder
	for k, s := range cands {
		fmt.Fprintf(&b, "%d. [%s] %s — %s", k+1, s.Desk, s.Title, clip(s.Lede, 240))
		if s.Byline != "" {
			fmt.Fprintf(&b, " (by %s)", strings.ReplaceAll(s.Byline, " | ", ", "))
		}
		if r, ok := ranks[s.URL]; ok && r.Best > 0 {
			fmt.Fprintf(&b, " [home page place %d", r.Best)
			if r.Pick {
				b.WriteString(", Editor's Pick")
			}
			b.WriteString("]")
		}
		b.WriteString("\n")
	}
	var ans struct {
		Front []int `json:"front"`
		Back  []int `json:"back"`
	}
	who, err := e.ask(ctx, fmt.Sprintf(dsFrontPrompt, nFront, nBack), b.String(), 600, &ans)
	if err != nil {
		return dsPicks{}, "", err
	}
	// The front page takes one sports and one business story at most; the
	// back page none (they have their own pages).
	used := map[int]bool{}
	pick := func(list []int, n int, most map[string]int) []string {
		var out []string
		took := map[string]int{}
		for _, k := range list {
			if k < 1 || k > len(cands) || used[k] || len(out) >= n {
				continue
			}
			d := cands[k-1].Desk
			if lim, ok := most[d]; ok && took[d] >= lim {
				continue
			}
			took[d]++
			used[k] = true
			out = append(out, cands[k-1].ID.String())
		}
		return out
	}
	p := dsPicks{Front: pick(ans.Front, nFront, map[string]int{deskSports: 1, deskBusiness: 1})}
	p.Back = pick(ans.Back, nBack, map[string]int{deskSports: 0, deskBusiness: 0})
	if len(p.Front) == 0 {
		return dsPicks{}, who, errors.New("no front page in the answer")
	}
	return p, who, nil
}

const dsReviewPrompt = `You are the chief sub-editor of The Daily Star checking tomorrow's e-paper before it goes out. Below is each page with its stories' headlines (stories marked "older" are earlier days' news, printed where a desk had little new). Note only real problems an editor would fix: the same news printed twice (two stories about the same event, or one story twice), a story on the wrong page (sport on a news page, a world story on the city page), a page whose lead is clearly weaker than a story further down, things that are not news (TV listings, promotions, advertisements). If there are none, give none.
Answer with JSON only, in this form: {"issues": [{"page": 3, "story": 12, "kind": "duplicate", "note": "short reason"}]}; kind is one of duplicate, wrong-page, not-news, other.`

// review has the AI editor read the laid-out edition's pages and note what
// an editor would fix.
func (e *dsEditor) review(ctx context.Context, pages []EditionPage, titles map[string]string, older map[string]bool) ([]dsIssue, string, error) {
	var b strings.Builder
	var heads []string // the stories' numbers: their headlines
	for _, p := range pages {
		if p.Cont || p.Layout == dsPhotosKey || len(p.Stories) == 0 {
			continue
		}
		name := p.Name
		if p.Group != "" {
			name = p.Group + " " + name
		}
		fmt.Fprintf(&b, "Page %d %s:\n", p.No, name)
		for _, id := range p.Stories {
			heads = append(heads, titles[id])
			fmt.Fprintf(&b, "  %d. %s", len(heads), titles[id])
			if older[id] {
				b.WriteString(" (older)")
			}
			b.WriteString("\n")
		}
	}
	var ans struct {
		Issues []struct {
			Page  int    `json:"page"`
			Story int    `json:"story"`
			Kind  string `json:"kind"`
			Note  string `json:"note"`
		} `json:"issues"`
	}
	who, err := e.ask(ctx, dsReviewPrompt, b.String(), 1500, &ans)
	if err != nil {
		return nil, "", err
	}
	var out []dsIssue
	for _, i := range ans.Issues {
		is := dsIssue{Page: i.Page, Kind: strings.ToLower(strings.TrimSpace(i.Kind)), Note: clip(i.Note, 300)}
		if i.Story >= 1 && i.Story <= len(heads) {
			is.Story = heads[i.Story-1]
		}
		if is.Note != "" || is.Story != "" {
			out = append(out, is)
		}
		if len(out) >= 40 {
			break
		}
	}
	return out, who, nil
}

// prepare is the AI editor's work before the layout: the day's unsure
// desks set (in stories) and the front and back pages chosen; done once a
// day, kept and given again when the edition is laid out again.
func (e *dsEditor) prepare(ctx context.Context, date string, stories []DSStory, ranks map[string]DSRank, nFront, nBack int) dsPicks {
	var note DSEditorNote
	if e.db.Where("date = ?", date).First(&note).Error == nil && note.Front != "" {
		var p dsPicks
		json.Unmarshal([]byte(note.Front), &p.Front)
		json.Unmarshal([]byte(note.Back), &p.Back)
		return p
	}
	note = DSEditorNote{Date: date}
	moved, who, err := e.fixDesks(ctx, stories)
	if err != nil {
		log.Printf("[ds] AI editor, desks: %v", err)
	}
	if who != "" {
		note.Model = who
	}
	raw, _ := json.Marshal(moved)
	note.Desks = string(raw)
	p, who, err := e.chooseFront(ctx, stories, ranks, nFront, nBack)
	if err != nil {
		log.Printf("[ds] AI editor, front page: %v", err)
		return dsPicks{}
	}
	if who != "" {
		note.Model = who
	}
	f, _ := json.Marshal(p.Front)
	bk, _ := json.Marshal(p.Back)
	note.Front, note.Back = string(f), string(bk)
	e.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "date"}}, DoUpdates: clause.AssignmentColumns([]string{"model", "front", "back", "desks", "updated_at"})}).Create(&note)
	log.Printf("[ds] AI editor (%s): %d stories put on their desks, the front page chosen (%d), the back page (%d)", note.Model, len(moved), len(p.Front), len(p.Back))
	return p
}

// editorNotes is the AI editor's work on an edition, on this computer
// only (/epaper/editor?date=2026-11-28; the latest without a date): the
// stories it put on other desks, the front and back pages it chose, the
// problems it found.
func (s *site) editorNotes(c *gin.Context) {
	if !s.ds || !onThisComputer(c.Request) {
		s.notFound(c)
		return
	}
	var note DSEditorNote
	q := s.db.Order("date desc")
	if d := c.Query("date"); d != "" {
		q = q.Where("date = ?", d)
	}
	data := map[string]any{}
	var dates []string
	s.db.Model(&DSEditorNote{}).Order("date desc").Limit(60).Pluck("date", &dates)
	data["Dates"] = dates
	if q.First(&note).Error == nil {
		var front, back []string
		var desks map[string]string
		var issues []dsIssue
		json.Unmarshal([]byte(note.Front), &front)
		json.Unmarshal([]byte(note.Back), &back)
		json.Unmarshal([]byte(note.Desks), &desks)
		json.Unmarshal([]byte(note.Issues), &issues)
		ids := append(append([]string{}, front...), back...)
		for id := range desks {
			ids = append(ids, id)
		}
		var list []DSStory
		if len(ids) > 0 {
			s.db.Select("id", "title", "desk", "url").Where("id IN ?", ids).Find(&list)
		}
		byID := map[string]DSStory{}
		for _, st := range list {
			byID[st.ID.String()] = st
		}
		type row struct{ Title, URL, Desk, From string }
		rows := func(ids []string) []row {
			var out []row
			for _, id := range ids {
				if st, ok := byID[id]; ok {
					out = append(out, row{Title: st.Title, URL: st.URL, Desk: st.Desk})
				}
			}
			return out
		}
		var moved []row
		for id, m := range desks {
			from, to, _ := strings.Cut(m, ">")
			if st, ok := byID[id]; ok {
				moved = append(moved, row{Title: st.Title, URL: st.URL, Desk: to, From: from})
			}
		}
		sort.Slice(moved, func(i, j int) bool { return moved[i].Title < moved[j].Title })
		data["Note"], data["Front"], data["Back"], data["Moved"], data["Issues"] = note, rows(front), rows(back), moved, issues
	}
	s.accountPage(c, http.StatusOK, "en_ep_editor.html", data)
}

// check is the AI editor's reading of the laid-out edition, once a day.
func (e *dsEditor) check(ctx context.Context, date string, pages []EditionPage, stories, older []DSStory) {
	var note DSEditorNote
	if e.db.Where("date = ?", date).First(&note).Error == nil && note.Reviewed {
		return
	}
	titles, old := map[string]string{}, map[string]bool{}
	for _, s := range stories {
		titles[s.ID.String()] = s.Title
	}
	for _, s := range older {
		titles[s.ID.String()] = s.Title
		old[s.ID.String()] = true
	}
	issues, who, err := e.review(ctx, pages, titles, old)
	if err != nil {
		log.Printf("[ds] AI editor, review: %v", err)
		return
	}
	raw, _ := json.Marshal(issues)
	note.Date, note.Issues, note.Reviewed = date, string(raw), true
	if note.Model == "" {
		note.Model = who
	}
	e.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "date"}}, DoUpdates: clause.AssignmentColumns([]string{"issues", "reviewed", "model", "updated_at"})}).Create(&note)
	log.Printf("[ds] AI editor (%s) read the edition: %d notes", who, len(issues))
}
