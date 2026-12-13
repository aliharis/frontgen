package generator

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/aliharis/frontgen/internal/config"
	"github.com/aliharis/frontgen/internal/content"
	"github.com/aliharis/frontgen/internal/render"
	"github.com/aliharis/frontgen/internal/safe"
)

// Options selects a project and whether drafts are part of the build.
type Options struct {
	Root          string
	IncludeDrafts bool
}

// Result is what a build produced.
type Result struct {
	Pages  int
	Output string
}

// Build writes a complete static site to the configured output directory.
// The new site is built in a sibling directory and swapped into place, so a
// failed build leaves the previous output untouched.
func Build(opts Options) (*Result, error) {
	prep, err := prepare(opts)
	if err != nil {
		return nil, err
	}
	final := prep.output
	tmp, err := os.MkdirTemp(filepath.Dir(final), ".frontgen-*")
	if err != nil {
		return nil, err
	}
	swapped := false
	defer func() {
		if !swapped {
			os.RemoveAll(tmp)
		}
	}()
	if err := safe.ValidateOutput(prep.root, tmp); err != nil {
		return nil, err
	}
	prep.output = tmp
	if err := copyTree(prep.staticDir, prep.output); err != nil {
		return nil, err
	}
	n, err := writeSite(prep)
	if err != nil {
		return nil, err
	}
	if err := replaceDir(final, tmp); err != nil {
		return nil, err
	}
	swapped = true
	return &Result{Pages: n, Output: final}, nil
}

// Render returns one page, including drafts, optionally replacing that file's
// source with overlay. It does not write the output directory.
func Render(opts Options, rel string, overlay []byte) ([]byte, error) {
	opts.IncludeDrafts = true
	prep, err := prepare(opts)
	if err != nil {
		return nil, err
	}
	rel = filepath.ToSlash(rel)
	if overlay != nil {
		page, err := content.Parse(rel, "", overlay)
		if err != nil {
			return nil, err
		}
		replaced := false
		pages := prep.pages
		for i, existing := range pages {
			if existing.RelPath == rel {
				page.AbsPath = existing.AbsPath
				pages[i] = page
				replaced = true
				break
			}
		}
		if !replaced {
			pages = append(pages, page)
		}
		prep.pages = pages
		prep.cat, err = newCatalog(prep.cfg, pages, prep.eng)
		if err != nil {
			return nil, err
		}
		bind(prep.eng, prep.cat)
	}
	v := prep.cat.byRel[rel]
	if v == nil {
		return nil, fmt.Errorf("no content file %s", rel)
	}
	return renderView(prep, v, prep.cat.data(v))
}

type prepared struct {
	root      string
	cfg       *config.Config
	pages     []*content.Page
	cat       *catalog
	eng       *render.Engine
	output    string
	staticDir string
	layouts   string
}

func prepare(opts Options) (*prepared, error) {
	root := opts.Root
	if root == "" {
		root = "."
	}
	var err error
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	cfg, err := config.Load(filepath.Join(root, "frontgen.yaml"))
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	contentDir := config.Path(root, cfg.Directories.Content)
	layouts := config.Path(root, cfg.Directories.Layouts)
	staticDir := config.Path(root, cfg.Directories.Static)
	output := config.Path(root, cfg.Directories.Output)
	if err := safe.ValidateOutput(root, output); err != nil {
		return nil, err
	}
	pages, err := content.Load(contentDir)
	if err != nil {
		return nil, err
	}
	if !opts.IncludeDrafts {
		filtered := pages[:0]
		for _, p := range pages {
			if !p.Draft {
				filtered = append(filtered, p)
			}
		}
		pages = filtered
	}
	sort.SliceStable(pages, func(i, j int) bool { return pages[i].RelPath < pages[j].RelPath })
	eng := render.New(layouts)
	cat, err := newCatalog(cfg, pages, eng)
	if err != nil {
		return nil, err
	}
	bind(eng, cat)
	return &prepared{
		root:      root,
		cfg:       cfg,
		pages:     pages,
		cat:       cat,
		eng:       eng,
		output:    output,
		staticDir: staticDir,
		layouts:   layouts,
	}, nil
}

func bind(eng *render.Engine, cat *catalog) {
	eng.SetFunc("section", func(name string) []*render.View { return cat.section(name) })
	eng.SetFunc("find", func(rel string) *render.View { return cat.byRel[filepath.ToSlash(rel)] })
	eng.SetFunc("allTags", func() []render.Tag { return cat.tags })
}

func writeSite(prep *prepared) (int, error) {
	n := 0
	var locs []loc
	for _, p := range prep.pages {
		v := prep.cat.byRel[p.RelPath]
		layout, err := render.Resolve(prep.layouts, p)
		if err != nil {
			return 0, err
		}
		buf, err := prep.eng.Render(layout, prep.cat.data(v))
		if err != nil {
			return 0, err
		}
		if err := writeFile(filepath.Join(prep.output, filepath.FromSlash(content.OutputRel(p.URL))), buf); err != nil {
			return 0, err
		}
		locs = append(locs, loc{URL: p.URL, When: v.Modified()})
		n++
	}
	tagLayout := filepath.Join(prep.layouts, "journal", "tag.html")
	if _, err := os.Stat(tagLayout); err == nil {
		for _, tag := range prep.cat.tags {
			buf, err := prep.eng.Render(tagLayout, prep.cat.tagData(tag))
			if err != nil {
				return 0, err
			}
			if err := writeFile(filepath.Join(prep.output, filepath.FromSlash(content.OutputRel(tag.URL))), buf); err != nil {
				return 0, err
			}
			locs = append(locs, loc{URL: tag.URL})
			n++
		}
	} else if len(prep.cat.tags) > 0 {
		return 0, fmt.Errorf("journal pages have tags but %s is missing", tagLayout)
	}
	notFound := filepath.Join(prep.layouts, "404.html")
	if _, err := os.Stat(notFound); err == nil {
		buf, err := prep.eng.Render(notFound, prep.cat.notFound())
		if err != nil {
			return 0, err
		}
		if err := writeFile(filepath.Join(prep.output, "404.html"), buf); err != nil {
			return 0, err
		}
		n++
	}
	if err := writeFeeds(prep, locs); err != nil {
		return 0, err
	}
	return n, nil
}

func renderView(prep *prepared, v *render.View, data render.Data) ([]byte, error) {
	page := &content.Page{RelPath: v.RelPath, URL: v.URL, Section: v.Section, IsIndex: v.IsIndex, Layout: layoutOf(prep, v)}
	// Prefer the layout stored on the original page. Views don't keep it,
	// so look it up from the loaded pages.
	for _, p := range prep.pages {
		if p.RelPath == v.RelPath {
			page = p
			break
		}
	}
	layout, err := render.Resolve(prep.layouts, page)
	if err != nil {
		return nil, err
	}
	return prep.eng.Render(layout, data)
}

func layoutOf(prep *prepared, v *render.View) string {
	for _, p := range prep.pages {
		if p.RelPath == v.RelPath {
			return p.Layout
		}
	}
	return ""
}

func replaceDir(final, tmp string) error {
	backup := final + ".bak"
	os.RemoveAll(backup)
	if _, err := os.Stat(final); err == nil {
		if err := os.Rename(final, backup); err != nil {
			return fmt.Errorf("move %s aside: %w", final, err)
		}
	}
	if err := os.Rename(tmp, final); err != nil {
		if _, statErr := os.Stat(backup); statErr == nil {
			_ = os.Rename(backup, final)
		}
		return fmt.Errorf("replace %s: %w", final, err)
	}
	if err := os.RemoveAll(backup); err != nil {
		return fmt.Errorf("remove previous %s: %w", final, err)
	}
	return nil
}

func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func copyTree(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("static directory %s is not a directory", src)
	}
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == ".DS_Store" || strings.HasPrefix(d.Name(), ".") && d.Name() != "." {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return writeFile(target, b)
	})
}
