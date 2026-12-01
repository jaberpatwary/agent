package handler

import (
	"fmt"
	"html/template"
	"strings"
	"time"

	endomain "bangla-news-aggregator/english/backend/domain"
	"bangla-news-aggregator/epaper/backend/domain"
)

// funcs are the template helpers the e-paper's pages use (as the hosted
// site has them).
func funcs() template.FuncMap {
	return template.FuncMap{
		"dict": func(kv ...any) map[string]any {
			m := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				m[fmt.Sprint(kv[i])] = kv[i+1]
			}
			return m
		},
		"at": func(list []domain.Article, i int) *domain.Article {
			if i < 0 || i >= len(list) {
				return nil
			}
			return &list[i]
		},
		"safeHTML":  func(s string) template.HTML { return template.HTML(s) },
		"year":      func() int { return time.Now().In(domain.Dhaka).Year() },
		"subLabel":  endomain.SubLabel,
		"upper":     strings.ToUpper,
		"lower":     strings.ToLower,
		"paperDate": func(t time.Time) string { return domain.PaperDate(t.In(domain.Dhaka)) },
		"hijri":     func(t time.Time) string { return domain.HijriDate(t.In(domain.Dhaka)) },
		"volNo":     func(t time.Time) string { return domain.VolNo(t.In(domain.Dhaka)) },
		"jumpHead":  domain.JumpHead,
		"folioName": domain.FolioName,
		"caption":   domain.Caption,
		"deckOf":    domain.DeckOf,
		"pagesLine": domain.PagesLine,
		"teasers":   domain.FrontTeasers,
		"bizTeaser": domain.BizTeaser,
	}
}
