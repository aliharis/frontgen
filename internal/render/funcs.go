package render

import (
	"fmt"
	"html/template"
	"sort"
	"strings"
	"time"

	"github.com/aliharis/frontgen/internal/content"
)

func baseFuncs() template.FuncMap {
	return template.FuncMap{
		"date":        formatDate,
		"day":         func(t time.Time) string { return format(t, "02") },
		"mon":         func(t time.Time) string { return strings.ToUpper(format(t, "Jan")) },
		"year":        func(t time.Time) string { return format(t, "2006") },
		"param":       param,
		"paramStr":    paramStr,
		"rows":        rows,
		"first":       first,
		"flagged":     flagged,
		"where":       where,
		"groupByYear": groupByYear,
		"categories":  categories,
		"has": func(p *View, key string) bool {
			if p == nil || p.Params == nil {
				return false
			}
			_, ok := p.Params[key]
			return ok
		},
		"get":  get,
		"slug": content.Slug,
	}
}

func format(t time.Time, layout string) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(layout)
}

func formatDate(t time.Time) string {
	return format(t, "2 January 2006")
}

func param(p *View, key string) any {
	if p == nil || p.Params == nil {
		return nil
	}
	return p.Params[key]
}

func get(m any, key string) string {
	mv, ok := m.(map[string]any)
	if !ok || mv == nil {
		return ""
	}
	v, ok := mv[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case bool, int, int64, uint64, float64:
		return fmt.Sprint(t)
	default:
		return ""
	}
}

func paramStr(p *View, key string) string {
	switch v := param(p, key).(type) {
	case string:
		return v
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

func rows(v any) []map[string]any {
	items, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		switch m := item.(type) {
		case map[string]any:
			out = append(out, m)
		}
	}
	return out
}

func first(n int, pages []*View) []*View {
	if n <= 0 || len(pages) == 0 {
		return []*View{}
	}
	if n > len(pages) {
		n = len(pages)
	}
	return pages[:n]
}

func flagged(key string, pages []*View) []*View {
	var out []*View
	for _, p := range pages {
		switch v := param(p, key).(type) {
		case bool:
			if v {
				out = append(out, p)
			}
		case string:
			if v == "true" || v == "yes" {
				out = append(out, p)
			}
		}
	}
	return out
}

func where(key, want string, pages []*View) []*View {
	var out []*View
	for _, p := range pages {
		if paramStr(p, key) == want {
			out = append(out, p)
		}
	}
	return out
}

func groupByYear(pages []*View) []Group {
	var groups []Group
	for _, p := range pages {
		label := "Undated"
		if !p.Date.IsZero() {
			label = p.Date.Format("2006")
		}
		if len(groups) == 0 || groups[len(groups)-1].Label != label {
			groups = append(groups, Group{Label: label})
		}
		groups[len(groups)-1].Pages = append(groups[len(groups)-1].Pages, p)
	}
	return groups
}

func categories(pages []*View) []string {
	preferred := []string{"Engineering", "Product", "Ventures", "Personal"}
	seen := map[string]bool{}
	for _, p := range pages {
		if c := paramStr(p, "category"); c != "" {
			seen[c] = true
		}
	}
	var out []string
	for _, c := range preferred {
		if seen[c] {
			out = append(out, c)
			delete(seen, c)
		}
	}
	rest := make([]string, 0, len(seen))
	for c := range seen {
		rest = append(rest, c)
	}
	sort.Strings(rest)
	return append(out, rest...)
}
