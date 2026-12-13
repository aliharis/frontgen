package render

import (
	"bytes"
	"fmt"
	"html/template"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/aliharis/frontgen/internal/content"
	"github.com/yuin/goldmark"
)

// Engine renders Markdown and HTML templates for one project.
type Engine struct {
	layouts string
	md      goldmark.Markdown
	funcs   template.FuncMap
}

// New returns an engine that reads layouts from dir.
func New(layouts string) *Engine {
	e := &Engine{
		layouts: layouts,
		md:      newMarkdown(),
		funcs:   baseFuncs(),
	}
	return e
}

// SetFunc adds a template function. Call it before rendering.
func (e *Engine) SetFunc(name string, fn any) {
	e.funcs[name] = fn
}

// Markdown renders source to HTML.
func (e *Engine) Markdown(src string) (template.HTML, error) {
	return renderMarkdown(e.md, src)
}

// Render executes layoutFile inside the base template.
func (e *Engine) Render(layoutFile string, data any) ([]byte, error) {
	partials, err := filepath.Glob(filepath.Join(e.layouts, "partials", "*.html"))
	if err != nil {
		return nil, err
	}
	files := append([]string{}, partials...)
	files = append(files, filepath.Join(e.layouts, "base.html"), layoutFile)
	for _, f := range files {
		if _, err := os.Stat(f); err != nil {
			return nil, fmt.Errorf("template %s: %w", f, err)
		}
	}
	t, err := template.New("root").Funcs(e.funcs).ParseFiles(files...)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", layoutFile, err)
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "base", data); err != nil {
		return nil, fmt.Errorf("render %s: %w", layoutFile, err)
	}
	return buf.Bytes(), nil
}

// Resolve picks a layout file for a content page.
//
// Order: front-matter layout, then the section path walked upward
// (list.html for _index.md, single.html otherwise), then the generic
// list or single template. The home page, when it sets no layout,
// looks for home.html, then index.html, then list.html.
func Resolve(layouts string, p *content.Page) (string, error) {
	var candidates []string
	if p.Layout != "" {
		candidates = append(candidates, p.Layout+".html")
	} else if p.URL == "/" {
		candidates = append(candidates, "home.html", "index.html", "list.html")
	} else {
		kind := "single.html"
		if p.IsIndex {
			kind = "list.html"
		}
		sec := p.Section
		for sec != "" && sec != "." {
			candidates = append(candidates, sec+"/"+kind)
			next := path.Dir(sec)
			if next == sec || next == "." {
				break
			}
			sec = next
		}
		candidates = append(candidates, kind)
	}
	for _, c := range candidates {
		full := filepath.Join(layouts, filepath.FromSlash(c))
		info, err := os.Stat(full)
		if err == nil && !info.IsDir() {
			return full, nil
		}
	}
	return "", fmt.Errorf("no template for %s (tried %s)", p.RelPath, strings.Join(candidates, ", "))
}
