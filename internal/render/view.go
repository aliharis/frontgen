package render

import (
	"html/template"
	"time"
)

// Site is the site-wide data available to every template.
type Site struct {
	Title       string
	Description string
	BaseURL     string
	Language    string
	Author      string
	Tagline     string
	Email       string
	Menu        []MenuItem
	Profiles    []Profile
}

// MenuItem is one primary navigation tab.
type MenuItem struct {
	Name    string
	URL     string
	Current bool
}

// Profile is an external link drawn as a stamp.
type Profile struct {
	Kicker string
	Name   string
	URL    string
	Tone   string
}

// View is one page, as a template sees it.
type View struct {
	Title           string
	Description     string
	URL             string
	RelPath         string
	Date            time.Time
	LastMod         time.Time
	Tags            []string
	Cover           string
	Weight          int
	Draft           bool
	Content         template.HTML
	ReadingMinutes  int
	Hand            string
	Section         string
	Params          map[string]any
	IsIndex         bool
}

// Modified is the date a sitemap should advertise.
func (v *View) Modified() time.Time {
	if v == nil {
		return time.Time{}
	}
	if !v.LastMod.IsZero() {
		return v.LastMod
	}
	return v.Date
}

// Tag is a generated journal tag page.
type Tag struct {
	Name  string
	Slug  string
	URL   string
	Count int
}

// Group is a year, or any other labelled run of pages.
type Group struct {
	Label string
	Pages []*View
}

// Data is the root value passed to a template.
type Data struct {
	Site   *Site
	Page   *View
	Pages  []*View
	Older  *View
	Newer  *View
	Tag    *Tag
	IsHome bool
}
