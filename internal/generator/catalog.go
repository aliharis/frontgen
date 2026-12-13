package generator

import (
	"fmt"
	"sort"
	"strings"

	"github.com/aliharis/frontgen/internal/config"
	"github.com/aliharis/frontgen/internal/content"
	"github.com/aliharis/frontgen/internal/render"
)

type catalog struct {
	cfg       *config.Config
	byRel     map[string]*render.View
	bySection map[string][]*render.View
	journal   []*render.View
	tags      []render.Tag
	tagPages  map[string][]*render.View
}

func newCatalog(cfg *config.Config, pages []*content.Page, eng *render.Engine) (*catalog, error) {
	c := &catalog{
		cfg:       cfg,
		byRel:     map[string]*render.View{},
		bySection: map[string][]*render.View{},
		tagPages:  map[string][]*render.View{},
	}
	for _, p := range pages {
		v := toView(p)
		html, err := eng.Markdown(p.Body)
		if err != nil {
			return nil, fmt.Errorf("markdown %s: %w", p.RelPath, err)
		}
		v.Content = html
		c.byRel[p.RelPath] = v
		if p.IsIndex {
			continue
		}
		c.bySection[p.Section] = append(c.bySection[p.Section], v)
	}
	for name := range c.bySection {
		sortViews(name, c.bySection[name])
	}
	c.journal = append([]*render.View(nil), c.bySection["journal"]...)
	c.collectTags()
	return c, nil
}

func (c *catalog) section(name string) []*render.View {
	s := c.bySection[name]
	if s == nil {
		return []*render.View{}
	}
	return s
}

func (c *catalog) data(v *render.View) render.Data {
	d := render.Data{
		Site:   c.site(v.URL),
		Page:   v,
		IsHome: v.URL == "/",
	}
	if v.IsIndex {
		d.Pages = c.section(v.Section)
	}
	if v.Section == "journal" && !v.IsIndex {
		d.Older, d.Newer = neighbors(c.journal, v.RelPath)
	}
	return d
}

func (c *catalog) tagData(tag render.Tag) render.Data {
	pages := c.tagPages[tag.Slug]
	v := &render.View{
		Title:       tag.Name,
		Description: "Notes filed under " + tag.Name + ".",
		URL:         tag.URL,
		Hand:        "one drawer of the card catalogue",
		Section:     "journal",
		Params:      map[string]any{},
	}
	return render.Data{
		Site:  c.site(tag.URL),
		Page:  v,
		Pages: pages,
		Tag:   &tag,
	}
}

func (c *catalog) notFound() render.Data {
	v := &render.View{
		Title:       "Lost in transit (404)",
		Description: "This page missed its connecting flight.",
		URL:         "/404.html",
		Hand:        "well, this is awkward",
		Params:      map[string]any{},
	}
	return render.Data{Site: c.site("/404.html"), Page: v}
}

func (c *catalog) site(pageURL string) *render.Site {
	menu := make([]render.MenuItem, len(c.cfg.Menu))
	for i, item := range c.cfg.Menu {
		menu[i] = render.MenuItem{Name: item.Name, URL: item.URL, Current: menuCurrent(item.URL, pageURL)}
	}
	profiles := make([]render.Profile, len(c.cfg.Profiles))
	for i, p := range c.cfg.Profiles {
		profiles[i] = render.Profile{Kicker: p.Kicker, Name: p.Name, URL: p.URL, Tone: p.Tone}
	}
	return &render.Site{
		Title:       c.cfg.Site.Title,
		Description: c.cfg.Site.Description,
		BaseURL:     c.cfg.Site.BaseURL,
		Language:    c.cfg.Site.Language,
		Author:      c.cfg.Site.Author,
		Tagline:     c.cfg.Site.Tagline,
		Email:       c.cfg.Site.Email,
		Menu:        menu,
		Profiles:    profiles,
	}
}

func (c *catalog) collectTags() {
	type acc struct {
		name  string
		pages []*render.View
	}
	byKey := map[string]*acc{}
	var order []string
	for _, p := range c.journal {
		for _, tag := range p.Tags {
			key := strings.ToLower(strings.TrimSpace(tag))
			if key == "" {
				continue
			}
			a := byKey[key]
			if a == nil {
				a = &acc{name: tag}
				byKey[key] = a
				order = append(order, key)
			}
			a.pages = append(a.pages, p)
		}
	}
	used := map[string]int{}
	for _, key := range order {
		a := byKey[key]
		slug := content.Slug(a.name)
		if slug == "" {
			continue
		}
		used[slug]++
		if used[slug] > 1 {
			slug = fmt.Sprintf("%s-%d", slug, used[slug])
		}
		t := render.Tag{
			Name:  a.name,
			Slug:  slug,
			URL:   "/journal/tags/" + slug + "/",
			Count: len(a.pages),
		}
		c.tags = append(c.tags, t)
		c.tagPages[slug] = a.pages
	}
	sort.SliceStable(c.tags, func(i, j int) bool {
		if c.tags[i].Count != c.tags[j].Count {
			return c.tags[i].Count > c.tags[j].Count
		}
		return c.tags[i].Name < c.tags[j].Name
	})
}

func toView(p *content.Page) *render.View {
	desc := p.Description
	if desc == "" {
		desc = content.Excerpt(p.Body, 180)
	}
	params := p.Params
	if params == nil {
		params = map[string]any{}
	}
	return &render.View{
		Title:          p.Title,
		Description:    desc,
		URL:            p.URL,
		RelPath:        p.RelPath,
		Date:           p.Date,
		LastMod:        p.LastMod,
		Tags:           append([]string(nil), p.Tags...),
		Cover:          p.Cover,
		Weight:         p.Weight,
		Draft:          p.Draft,
		ReadingMinutes: content.ReadingMinutes(p.Body),
		Hand:           p.Hand,
		Section:        p.Section,
		Params:         params,
		IsIndex:        p.IsIndex,
	}
}

func sortViews(section string, pages []*render.View) {
	if section == "journal" || strings.HasPrefix(section, "journal/") {
		sort.SliceStable(pages, func(i, j int) bool {
			if !pages[i].Date.Equal(pages[j].Date) {
				return pages[i].Date.After(pages[j].Date)
			}
			return pages[i].Title < pages[j].Title
		})
		return
	}
	sort.SliceStable(pages, func(i, j int) bool {
		if pages[i].Weight != pages[j].Weight {
			return pages[i].Weight < pages[j].Weight
		}
		return pages[i].Title < pages[j].Title
	})
}

func neighbors(list []*render.View, rel string) (older, newer *render.View) {
	for i, p := range list {
		if p.RelPath != rel {
			continue
		}
		if i > 0 {
			newer = list[i-1]
		}
		if i+1 < len(list) {
			older = list[i+1]
		}
		return older, newer
	}
	return nil, nil
}

func menuCurrent(itemURL, pageURL string) bool {
	if itemURL == "/" {
		return pageURL == "/"
	}
	if !strings.HasSuffix(itemURL, "/") {
		itemURL += "/"
	}
	return pageURL == itemURL || strings.HasPrefix(pageURL, itemURL)
}
