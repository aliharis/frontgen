package studio

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aliharis/frontgen/internal/content"
)

func TestStudioGuardsAndFileAPI(t *testing.T) {
	root := t.TempDir()
	must := func(rel, body string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	must("frontgen.yaml", "site:\n  title: Test\n")
	must("layouts/base.html", "{{ define \"base\" }}<html><body>{{ block \"main\" . }}{{ end }}</body></html>{{ end }}\n")
	must("layouts/single.html", "{{ define \"main\" }}{{ .Page.Title }}{{ .Page.Content }}{{ end }}\n")
	must("layouts/home.html", "{{ define \"main\" }}{{ .Page.Title }}{{ end }}\n")
	must("content/note.md", "---\nrole: Co-founder\ntitle: Old\n---\n\nKeep this.\n")

	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	req := httptest.NewRequest(http.MethodGet, "/api/tree", nil)
	req.Host = "evil.example"
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("public host: %d", rec.Code)
	}

	res, err := http.Get(ts.URL + "/api/file?path=content/../../frontgen.yaml")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("escape: %d", res.StatusCode)
	}

	res, err = http.Get(ts.URL + "/api/file?path=content/note.md")
	if err != nil {
		t.Fatal(err)
	}
	var opened struct {
		Hash string `json:"hash"`
		Raw  string `json:"raw"`
	}
	if err := json.NewDecoder(res.Body).Decode(&opened); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	put := func(hash, raw string) *http.Response {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"path": "content/note.md", "hash": hash, "raw": raw})
		req, err := http.NewRequest(http.MethodPut, ts.URL+"/api/file", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Frontgen", "1")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	res = put(opened.Hash, opened.Raw+"\nMore.\n")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("save: %d", res.StatusCode)
	}
	res.Body.Close()
	res = put(opened.Hash, "stale")
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("conflict: %d", res.StatusCode)
	}
	res.Body.Close()

	raw := "---\nrole: Co-founder\ntitle: Old\ncustom:\n  - a\n---\n\nBody\n"
	payload, _ := json.Marshal(map[string]any{
		"raw": raw,
		"meta": map[string]any{"title": "New", "draft": true, "tags": []string{" Payments ", "Islands"}},
	})
	req, err = http.NewRequest(http.MethodPost, ts.URL+"/api/rewrite", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Frontgen", "1")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var rewritten struct {
		Raw string `json:"raw"`
	}
	if err := json.NewDecoder(res.Body).Decode(&rewritten); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	page, err := content.Parse("x.md", "", []byte(rewritten.Raw))
	if err != nil {
		t.Fatal(err)
	}
	if page.Title != "New" || !page.Draft || page.Params["role"] != "Co-founder" || !strings.Contains(page.Body, "Body") {
		t.Fatalf("rewrite lost content: %+v %s", page, rewritten.Raw)
	}
	if len(page.Tags) != 2 || page.Tags[0] != "Payments" || page.Tags[1] != "Islands" {
		t.Fatalf("tags = %#v", page.Tags)
	}

	req, err = http.NewRequest(http.MethodDelete, ts.URL+"/api/file?path=content/note.md", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Frontgen", "1")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("delete without confirm: %d", res.StatusCode)
	}

	created, _ := json.Marshal(map[string]string{"path": "content/journal/fresh.md", "title": "Fresh"})
	req, err = http.NewRequest(http.MethodPost, ts.URL+"/api/file", bytes.NewReader(created))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Frontgen", "1")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d", res.StatusCode)
	}
	b, err := os.ReadFile(filepath.Join(root, "content", "journal", "fresh.md"))
	if err != nil || !strings.Contains(string(b), "draft: true") {
		t.Fatalf("new page: %v %s", err, b)
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", "../../nope.png")
	if err != nil {
		t.Fatal(err)
	}
	png := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 0}
	if _, err := part.Write(png); err != nil {
		t.Fatal(err)
	}
	mw.Close()
	req, err = http.NewRequest(http.MethodPost, ts.URL+"/api/upload", &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Frontgen", "1")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var uploaded struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(res.Body).Decode(&uploaded); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if uploaded.URL != "/images/nope.png" {
		t.Fatalf("upload url %s", uploaded.URL)
	}
	if _, err := os.Stat(filepath.Join(root, "nope.png")); !os.IsNotExist(err) {
		t.Fatal("upload escaped the images directory")
	}
	if _, err := os.Stat(filepath.Join(root, "static", "images", "nope.png")); err != nil {
		t.Fatal(err)
	}
}
