package content

import (
	"strings"
	"testing"
	"time"
)

func TestSplitMatterKeepsBodyFences(t *testing.T) {
	src := "---\ntitle: Hello\n---\n\nA line\n\n---\n\nnot front matter\n"
	matter, body, has := SplitMatter(src)
	if !has {
		t.Fatal("expected front matter")
	}
	if !strings.Contains(matter, "title: Hello") {
		t.Fatalf("matter = %q", matter)
	}
	if !strings.Contains(body, "---\n\nnot front matter") {
		t.Fatalf("body = %q", body)
	}
}

func TestParseKnownAndCustomFields(t *testing.T) {
	src := []byte("---\ntitle: Payer\ndate: 2026-01-02\ndraft: true\ntags:\n  - Payments\nrole: Co-founder\nweight: 2\n---\n\n# Ignored heading\n\nHello\n")
	p, err := Parse("work/payer.md", "/tmp/payer.md", src)
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "Payer" || !p.Draft || p.URL != "/work/payer/" {
		t.Fatalf("page = %+v", p)
	}
	if !p.Date.Equal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)) && p.Date.Format("2006-01-02") != "2026-01-02" {
		t.Fatalf("date = %s", p.Date)
	}
	if p.Params["role"] != "Co-founder" {
		t.Fatalf("params = %#v", p.Params)
	}
	if _, ok := p.Params["title"]; ok {
		t.Fatal("title should not be in params")
	}
	if p.Weight != 2 || !p.HasWeight {
		t.Fatalf("weight = %d %v", p.Weight, p.HasWeight)
	}
}

func TestPermalink(t *testing.T) {
	cases := []struct {
		rel, slug, want string
	}{
		{"_index.md", "", "/"},
		{"about.md", "", "/about/"},
		{"work/_index.md", "", "/work/"},
		{"work/payer.md", "", "/work/payer/"},
		{"work/payer.md", "payments", "/work/payments/"},
		{"work/kodefly/one.md", "", "/work/kodefly/one/"},
		{"journal/_index.md", "", "/journal/"},
	}
	for _, tc := range cases {
		if got := Permalink(tc.rel, tc.slug); got != tc.want {
			t.Errorf("Permalink(%q, %q) = %q, want %q", tc.rel, tc.slug, got, tc.want)
		}
	}
}

func TestRewritePreservesUnknownKeysAndBody(t *testing.T) {
	src := "---\nrole: Co-founder\ntitle: Old\ncustom:\n  - a\n  - b\n---\n\nKeep **this** exactly.\n\n---\n\nstill the body\n"
	w := 4
	out, err := Rewrite(src, Meta{
		Title: "New",
		Draft: true,
		Tags:  []string{"Payments", " Islands "},
		Date:  "2026-12-13",
		Weight: &w,
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse("x.md", "x.md", []byte(out))
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "New" || !p.Draft || p.Date.Format("2006-01-02") != "2026-12-13" || p.Weight != 4 {
		t.Fatalf("rewritten page = %+v", p)
	}
	if p.Params["role"] != "Co-founder" {
		t.Fatalf("role lost: %#v", p.Params)
	}
	if !strings.Contains(p.Body, "Keep **this** exactly.") || !strings.Contains(p.Body, "still the body") {
		t.Fatalf("body changed: %q", p.Body)
	}
	if len(p.Tags) != 2 || p.Tags[0] != "Payments" || p.Tags[1] != "Islands" {
		t.Fatalf("tags = %#v", p.Tags)
	}
}

func TestRewriteRejectsBadDate(t *testing.T) {
	_, err := Rewrite("---\ntitle: T\n---\n\nHi\n", Meta{Title: "T", Date: "13/12/2026"})
	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestSlug(t *testing.T) {
	if got := Slug("ISO 20022"); got != "iso-20022" {
		t.Fatal(got)
	}
	if got := Slug("  the maldives "); got != "the-maldives" {
		t.Fatal(got)
	}
}
