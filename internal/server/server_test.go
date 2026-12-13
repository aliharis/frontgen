package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServeInjectsReloadWithoutWritingIt(t *testing.T) {
	dir := t.TempDir()
	html := []byte("<html><body>Hi</body></html>")
	if err := os.WriteFile(filepath.Join(dir, "index.html"), html, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "404.html"), []byte("<html><body>Missing</body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newSite(dir)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "EventSource") || !strings.Contains(rec.Body.String(), "Hi") {
		t.Fatalf("home: %d %s", rec.Code, rec.Body.String())
	}
	disk, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil || strings.Contains(string(disk), "EventSource") {
		t.Fatalf("reload script was written to disk: %s", disk)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/no-such-page", nil))
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), "Missing") {
		t.Fatalf("404: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSkipOutputEvents(t *testing.T) {
	root := t.TempDir()
	if skipEvent(root, filepath.Join(root, "public"), filepath.Join(root, "public", "index.html")) != true {
		t.Fatal("output event should be ignored")
	}
	if skipEvent(root, filepath.Join(root, "public"), filepath.Join(root, "content", "a.md")) {
		t.Fatal("content event should be watched")
	}
	if skipEvent(root, filepath.Join(root, "public"), filepath.Join(root, "frontgen.yaml")) {
		t.Fatal("config event should be watched")
	}
}
