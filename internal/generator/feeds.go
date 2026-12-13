package generator

import (
	"encoding/xml"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type loc struct {
	URL  string
	When time.Time
}

func writeFeeds(prep *prepared, locs []loc) error {
	sort.Slice(locs, func(i, j int) bool { return locs[i].URL < locs[j].URL })
	sm, err := sitemap(prep.cfg.Site.BaseURL, locs)
	if err != nil {
		return err
	}
	if err := writeFile(filepath.Join(prep.output, "sitemap.xml"), sm); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(prep.output, "robots.txt"), robots(prep.cfg.Site.BaseURL)); err != nil {
		return err
	}
	feed, err := rss(prep)
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(prep.output, "journal", "feed.xml"), feed)
}

func sitemap(base string, locs []loc) ([]byte, error) {
	type url struct {
		Loc     string `xml:"loc"`
		LastMod string `xml:"lastmod,omitempty"`
	}
	type set struct {
		XMLName xml.Name `xml:"urlset"`
		Xmlns   string   `xml:"xmlns,attr"`
		URLs    []url    `xml:"url"`
	}
	doc := set{Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	for _, l := range locs {
		entry := url{Loc: absolute(base, l.URL)}
		if !l.When.IsZero() {
			entry.LastMod = l.When.UTC().Format("2006-01-02")
		}
		doc.URLs = append(doc.URLs, entry)
	}
	out, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), out...), nil
}

func robots(base string) []byte {
	var b strings.Builder
	b.WriteString("User-agent: *\nAllow: /\n")
	if base != "" {
		b.WriteString("\nSitemap: " + absolute(base, "/sitemap.xml") + "\n")
	}
	return []byte(b.String())
}

func rss(prep *prepared) ([]byte, error) {
	type item struct {
		Title   string `xml:"title"`
		Link    string `xml:"link"`
		Desc    string `xml:"description"`
		PubDate string `xml:"pubDate"`
		GUID    string `xml:"guid"`
	}
	type channel struct {
		Title       string `xml:"title"`
		Link        string `xml:"link"`
		Description string `xml:"description"`
		Items       []item `xml:"item"`
	}
	type feed struct {
		XMLName xml.Name `xml:"rss"`
		Version string   `xml:"version,attr"`
		Channel channel  `xml:"channel"`
	}
	base := prep.cfg.Site.BaseURL
	ch := channel{
		Title:       prep.cfg.Site.Title + " journal",
		Link:        absolute(base, "/journal/"),
		Description: prep.cfg.Site.Description,
	}
	for _, p := range prep.cat.journal {
		it := item{
			Title: p.Title,
			Link:  absolute(base, p.URL),
			Desc:  p.Description,
			GUID:  absolute(base, p.URL),
		}
		if !p.Date.IsZero() {
			it.PubDate = p.Date.UTC().Format(time.RFC1123Z)
		}
		ch.Items = append(ch.Items, it)
	}
	out, err := xml.MarshalIndent(feed{Version: "2.0", Channel: ch}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), out...), nil
}

func absolute(base, p string) string {
	if base == "" {
		return p
	}
	if p == "" {
		p = "/"
	}
	return strings.TrimRight(base, "/") + p
}
