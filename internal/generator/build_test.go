package generator

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildExcludesDraftsAndIsRepeatable(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("frontgen.yaml", "site:\n  title: Test\n  baseURL: https://example.com\n")
	write("layouts/base.html", "{{ define \"base\" }}<html><body>{{ block \"main\" . }}{{ end }}</body></html>{{ end }}\n")
	write("layouts/home.html", "{{ define \"main\" }}<h1>{{ .Page.Title }}</h1>{{ .Page.Content }}{{ end }}\n")
	write("layouts/single.html", "{{ define \"main\" }}<article>{{ .Page.Title }}</article>{{ .Page.Content }}{{ end }}\n")
	write("layouts/list.html", "{{ define \"main\" }}<h1>{{ .Page.Title }}</h1>{{ end }}\n")
	write("layouts/journal/tag.html", "{{ define \"main\" }}<h1>{{ .Tag.Name }}</h1>{{ range .Pages }}{{ .Title }}{{ end }}{{ end }}\n")
	write("layouts/404.html", "{{ define \"main\" }}<p>missing</p>{{ end }}\n")
	write("content/_index.md", "---\ntitle: Home\n---\n\nHello\n")
	write("content/journal/hello.md", "---\ntitle: Hello\ndate: 2026-01-02\ntags: [Notes]\n---\n\nPublished\n")
	write("content/journal/secret.md", "---\ntitle: Secret\ndraft: true\ndate: 2026-02-02\n---\n\nHidden draft\n")
	write("static/css/site.css", "body{color:black}\n")
	write("static/.hidden", "nope\n")

	res, err := Build(Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	pub := filepath.Join(root, "public")
	if res.Output != pub {
		t.Fatalf("output %s", res.Output)
	}
	home, err := os.ReadFile(filepath.Join(pub, "index.html"))
	if err != nil || !bytes.Contains(home, []byte("Home")) {
		t.Fatalf("home: %v %s", err, home)
	}
	if _, err := os.Stat(filepath.Join(pub, "journal", "hello", "index.html")); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(pub, "journal", "secret", "index.html")
	if _, err := os.Stat(secret); !os.IsNotExist(err) {
		t.Fatal("draft was published")
	}
	css, err := os.ReadFile(filepath.Join(pub, "css", "site.css"))
	if err != nil || string(css) != "body{color:black}\n" {
		t.Fatalf("static: %v %q", err, css)
	}
	if _, err := os.Stat(filepath.Join(pub, ".hidden")); !os.IsNotExist(err) {
		t.Fatal("dotfile was copied")
	}
	site, err := os.ReadFile(filepath.Join(pub, "sitemap.xml"))
	if err != nil || !bytes.Contains(site, []byte("https://example.com/journal/hello/")) || bytes.Contains(site, []byte("secret")) {
		t.Fatalf("sitemap: %s", site)
	}
	if _, err := os.Stat(filepath.Join(pub, "journal", "feed.xml")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(pub, "404.html")); err != nil {
		t.Fatal(err)
	}
	tag, err := os.ReadFile(filepath.Join(pub, "journal", "tags", "notes", "index.html"))
	if err != nil || !bytes.Contains(tag, []byte("Notes")) || !bytes.Contains(tag, []byte("Hello")) {
		t.Fatalf("tag page: %v %s", err, tag)
	}

	first := snapshot(t, pub)
	if _, err := Build(Options{Root: root}); err != nil {
		t.Fatal(err)
	}
	second := snapshot(t, pub)
	if !same(first, second) {
		t.Fatal("second build differed")
	}

	if err := os.Remove(filepath.Join(root, "content", "journal", "hello.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(Options{Root: root}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(pub, "journal", "hello", "index.html")); !os.IsNotExist(err) {
		t.Fatal("deleted page is still in the output")
	}
}

func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func same(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
