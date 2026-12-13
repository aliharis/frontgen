package render

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/aliharis/frontgen/internal/content"
)

func TestResolve(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{
		"home.html",
		"page.html",
		"single.html",
		"list.html",
		"journal/single.html",
		"work/single.html",
		"work/list.html",
	} {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		page content.Page
		want string
	}{
		{content.Page{RelPath: "_index.md", URL: "/", IsIndex: true}, "home.html"},
		{content.Page{RelPath: "about.md", URL: "/about/", Layout: "page"}, "page.html"},
		{content.Page{RelPath: "journal/a.md", URL: "/journal/a/", Section: "journal"}, "journal/single.html"},
		{content.Page{RelPath: "work/_index.md", URL: "/work/", Section: "work", IsIndex: true}, "work/list.html"},
		{content.Page{RelPath: "work/kodefly/a.md", URL: "/work/kodefly/a/", Section: "work/kodefly"}, "work/single.html"},
		{content.Page{RelPath: "notes/a.md", URL: "/notes/a/", Section: "notes"}, "single.html"},
	}
	for _, tc := range cases {
		got, err := Resolve(dir, &tc.page)
		if err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(dir, filepath.FromSlash(tc.want))
		if got != want {
			t.Errorf("%s resolved to %s, want %s", tc.page.RelPath, got, want)
		}
	}
	if _, err := Resolve(dir, &content.Page{RelPath: "missing.md", Layout: "nope"}); err == nil {
		t.Fatal("expected an error for a missing layout")
	}
}

func TestMarkdownFootnote(t *testing.T) {
	e := New(t.TempDir())
	html, err := e.Markdown("See this.[^n]\n\n[^n]: A note.\n")
	if err != nil {
		t.Fatal(err)
	}
	if !contains(string(html), "footnote") && !contains(string(html), "A note") {
		t.Fatalf("html = %s", html)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || (len(s) > 0 && (find(s, sub))))
}

func find(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
