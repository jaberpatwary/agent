package handler

import (
	"fmt"
	"html/template"
	"strings"
	"time"
	"unicode"

	endomain "bangla-news-aggregator/english/backend/domain"
	"bangla-news-aggregator/epaper/backend/domain"
)

// funcs are the helpers the e-paper's templates call.
func funcs() template.FuncMap {
	return template.FuncMap{
		"dict": func(kv ...any) map[string]any {
			m := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				m[fmt.Sprint(kv[i])] = kv[i+1]
			}
			return m
		},
		"safeHTML":     func(s string) template.HTML { return template.HTML(s) },
		"year":         func() int { return time.Now().In(endomain.Dhaka).Year() },
		"upper":        strings.ToUpper,
		"lower":        strings.ToLower,
		"subLabel":     endomain.SubLabel,
		"dayLabel":     func(d string) string { t, _ := time.Parse("2006-01-02", d); return t.Format("2 Jan 2006") },
		"paperDate":    func(t time.Time) string { return domain.PaperDate(t.In(endomain.Dhaka)) },
		"hijri":        func(t time.Time) string { return domain.HijriDate(t.In(endomain.Dhaka)) },
		"volNo":        func(t time.Time) string { return domain.VolNo(t.In(endomain.Dhaka)) },
		"jumpHead":     domain.JumpHead,
		"folioName":    domain.FolioName,
		"caption":      domain.Caption,
		"bylineOf":     domain.BylineOf,
		"photoCredit":  domain.PhotoCredit,
		"photoCaption": domain.PhotoCaption,
		"deckOf":       domain.DeckOf,
		"pagesLine":    domain.PagesLine,
		"teasers":      domain.FrontTeasers,
		"bizTeaser":    domain.BizTeaser,

		"storiesAndFillers": storiesAndFillers,
		"epImg":             domain.EPImg,
		"textOnly":          textOnly,
		"smallPhotos":       smallPhotos,
		"initial":           initial,
	}
}

// initial is the first letter of a name, as the reader's round picture
// shows it ("J" for jaber).
func initial(name string) string {
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return strings.ToUpper(string(r))
		}
	}
	return "?"
}

// storiesAndFillers are a page's stories and the older ones it may print.
func storiesAndFillers(p domain.DrawnPage) []endomain.Article {
	return append(append([]endomain.Article(nil), p.Stories...), p.Fillers...)
}
