package content

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Page is one Markdown file under the content directory.
type Page struct {
	RelPath     string
	AbsPath     string
	Title       string
	Description string
	Date        time.Time
	LastMod     time.Time
	HasDate     bool
	HasLastMod  bool
	Slug        string
	Layout      string
	Draft       bool
	Tags        []string
	Cover       string
	Weight      int
	HasWeight   bool
	Hand        string
	Params      map[string]any
	Body        string
	IsIndex     bool
	Section     string
	URL         string
}

// Meta is the front matter Studio's form edits. Other keys are left alone.
type Meta struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Date        string   `json:"date"`
	Draft       bool     `json:"draft"`
	Tags        []string `json:"tags"`
	Slug        string   `json:"slug"`
	Layout      string   `json:"layout"`
	Cover       string   `json:"cover"`
	Weight      *int     `json:"weight"`
}

// Meta returns the form fields for this page.
func (p *Page) Meta() Meta {
	m := Meta{
		Title:       p.Title,
		Description: p.Description,
		Draft:       p.Draft,
		Tags:        append([]string(nil), p.Tags...),
		Slug:        p.Slug,
		Layout:      p.Layout,
		Cover:       p.Cover,
	}
	if m.Tags == nil {
		m.Tags = []string{}
	}
	if p.HasDate {
		m.Date = p.Date.Format("2006-01-02")
	}
	if p.HasWeight {
		w := p.Weight
		m.Weight = &w
	}
	return m
}

// Load walks dir and parses every Markdown file.
func Load(dir string) ([]*Page, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("content directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("content directory %s is not a directory", dir)
	}
	rootReal, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	var pages []*Page
	err = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if name != "." && strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			if name != filepath.Base(dir) && strings.HasPrefix(name, "_") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(name), ".md") {
			return nil
		}
		if strings.HasPrefix(name, "_") && name != "_index.md" {
			return nil
		}
		if strings.HasPrefix(name, ".") {
			return nil
		}
		real, err := filepath.EvalSymlinks(p)
		if err != nil {
			return err
		}
		relReal, err := filepath.Rel(rootReal, real)
		if err != nil || relReal == ".." || strings.HasPrefix(relReal, ".."+string(filepath.Separator)) {
			return fmt.Errorf("%s points outside the content directory", p)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		page, err := Parse(filepath.ToSlash(rel), p, b)
		if err != nil {
			return err
		}
		pages = append(pages, page)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return pages, nil
}

// Parse reads one Markdown document.
func Parse(rel, abs string, src []byte) (*Page, error) {
	if !utf8.Valid(src) {
		return nil, fmt.Errorf("%s is not valid UTF-8", rel)
	}
	text := string(src)
	matter, body, has := SplitMatter(text)
	page := &Page{
		RelPath: filepath.ToSlash(rel),
		AbsPath: abs,
		Body:    body,
		Params:  map[string]any{},
	}
	if !has {
		page.Body = text
	}
	raw := map[string]any{}
	if has && strings.TrimSpace(matter) != "" {
		if err := yaml.Unmarshal([]byte(matter), &raw); err != nil {
			return nil, fmt.Errorf("%s: front matter: %w", rel, err)
		}
	}
	page.Title = asString(raw["title"])
	page.Description = asString(raw["description"])
	if t, ok := asTime(raw["date"]); ok {
		page.Date = t
		page.HasDate = true
	}
	if t, ok := asTime(raw["lastmod"]); ok {
		page.LastMod = t
		page.HasLastMod = true
	}
	page.Slug = asString(raw["slug"])
	page.Layout = asString(raw["layout"])
	page.Draft = asBool(raw["draft"])
	page.Tags = asStrings(raw["tags"])
	page.Cover = asString(raw["cover"])
	if n, ok := asInt(raw["weight"]); ok {
		page.Weight = n
		page.HasWeight = true
	}
	page.Hand = asString(raw["hand"])
	if page.Title == "" {
		if h := headingTitle(page.Body); h != "" {
			page.Title = h
		} else {
			page.Title = humanize(path.Base(page.RelPath))
		}
	}
	for k, v := range raw {
		if knownKey(k) {
			continue
		}
		page.Params[k] = v
	}
	page.IsIndex = path.Base(page.RelPath) == "_index.md"
	page.Section = sectionOf(page.RelPath)
	page.URL = Permalink(page.RelPath, page.Slug)
	return page, nil
}

// Permalink is the site path for a content file. slug replaces the filename.
func Permalink(rel, slug string) string {
	rel = strings.TrimPrefix(path.Clean("/"+filepath.ToSlash(rel)), "/")
	dir := path.Dir(rel)
	name := strings.TrimSuffix(path.Base(rel), path.Ext(rel))
	if slug != "" {
		name = slug
	}
	if name == "_index" {
		if dir == "." {
			return "/"
		}
		return "/" + dir + "/"
	}
	if dir == "." {
		return "/" + name + "/"
	}
	return "/" + dir + "/" + name + "/"
}

// OutputRel is the file written for a site path, relative to the output directory.
func OutputRel(urlPath string) string {
	if urlPath == "" || urlPath == "/" {
		return "index.html"
	}
	return strings.Trim(urlPath, "/") + "/index.html"
}

// SplitMatter separates YAML front matter from the body.
// The closing fence is a line whose entire content is "---".
func SplitMatter(src string) (matter, body string, has bool) {
	s := strings.TrimPrefix(src, "\uFEFF")
	if !strings.HasPrefix(s, "---") {
		return "", src, false
	}
	rest := s[3:]
	switch {
	case strings.HasPrefix(rest, "\r\n"):
		rest = rest[2:]
	case strings.HasPrefix(rest, "\n"):
		rest = rest[1:]
	default:
		return "", src, false
	}
	const marker = "\n---"
	search := rest
	offset := 0
	for {
		i := strings.Index(search, marker)
		if i < 0 {
			return "", src, false
		}
		after := search[i+len(marker):]
		if after == "" || strings.HasPrefix(after, "\n") || strings.HasPrefix(after, "\r\n") {
			matter = rest[:offset+i]
			switch {
			case strings.HasPrefix(after, "\r\n"):
				body = after[2:]
			case strings.HasPrefix(after, "\n"):
				body = after[1:]
			default:
				body = after
			}
			return matter, body, true
		}
		offset += i + 1
		search = rest[offset:]
	}
}

// ReadingMinutes estimates reading time at 200 words a minute.
func ReadingMinutes(body string) int {
	n := len(strings.Fields(body))
	if n == 0 {
		return 0
	}
	m := (n + 199) / 200
	if m < 1 {
		return 1
	}
	return m
}

// Excerpt is a plain-text snippet of Markdown, used when a page has no description.
func Excerpt(md string, limit int) string {
	if limit <= 0 {
		return ""
	}
	var b strings.Builder
	for _, line := range strings.Split(md, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "---") {
			continue
		}
		trim = strings.TrimLeft(trim, "#>*- ")
		trim = strings.ReplaceAll(trim, "**", "")
		trim = strings.ReplaceAll(trim, "*", "")
		trim = strings.ReplaceAll(trim, "`", "")
		if trim == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(trim)
		if b.Len() > limit {
			break
		}
	}
	s := strings.Join(strings.Fields(b.String()), " ")
	if len(s) <= limit {
		return s
	}
	s = s[:limit]
	if i := strings.LastIndex(s, " "); i > 40 {
		s = s[:i]
	}
	return s + "…"
}

// Slug makes a URL segment from a title or filename.
func Slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	dash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func sectionOf(rel string) string {
	dir := path.Dir(filepath.ToSlash(rel))
	if dir == "." {
		return ""
	}
	return dir
}

func headingTitle(body string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
	}
	return ""
}

func humanize(filename string) string {
	name := strings.TrimSuffix(filename, filepath.Ext(filename))
	if name == "_index" {
		return ""
	}
	name = strings.ReplaceAll(name, "-", " ")
	name = strings.ReplaceAll(name, "_", " ")
	return strings.TrimSpace(name)
}

func knownKey(k string) bool {
	switch k {
	case "title", "description", "date", "lastmod", "slug", "layout", "draft", "tags", "cover", "weight":
		return true
	default:
		return false
	}
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func asBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t == "true" || t == "yes"
	default:
		return false
	}
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case uint64:
		return int(n), true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}

func asTime(v any) (time.Time, bool) {
	switch t := v.(type) {
	case time.Time:
		return t, !t.IsZero()
	case string:
		for _, layout := range []string{"2006-01-02", time.RFC3339, "2006-01-02 15:04"} {
			if parsed, err := time.Parse(layout, strings.TrimSpace(t)); err == nil {
				return parsed, true
			}
		}
	}
	return time.Time{}, false
}

func asStrings(v any) []string {
	switch t := v.(type) {
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	case []string:
		return t
	default:
		return nil
	}
}
