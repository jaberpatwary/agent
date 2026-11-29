package handler

import (
	"fmt"
	"html/template"
	"strings"
	"time"

	"bangla-news-aggregator/english/backend/domain"
)

// funcs are the helpers the English templates call.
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
		"enToday":      func() string { return time.Now().In(domain.Dhaka).Format("Monday, January 2, 2006") },
		"year":         func() int { return time.Now().In(domain.Dhaka).Year() },
		"enAgo":        enAgo,
		"enDate":       func(t time.Time) string { return t.In(domain.Dhaka).Format("2 January 2006") },
		"enDateTime":   func(t time.Time) string { return t.In(domain.Dhaka).Format("2 January 2006, 15:04") },
		"iso":          func(t time.Time) string { return t.In(domain.Dhaka).Format(time.RFC3339) },
		"sectionLabel": domain.SectionLabel,
		"subLabel":     domain.SubLabel,
		"upper":        strings.ToUpper,
		"lower":        strings.ToLower,
	}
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
	return t.In(domain.Dhaka).Format("2 January 2006")
}
