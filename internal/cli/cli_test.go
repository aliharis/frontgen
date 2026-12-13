package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInitAndBuild(t *testing.T) {
	dir := t.TempDir()
	if code := Run([]string{"init", dir}); code != 0 {
		t.Fatalf("init exit %d", code)
	}
	if code := Run([]string{"init", dir}); code != 1 {
		t.Fatalf("second init exit %d, want 1", code)
	}
	if code := Run([]string{"build", "--root", dir}); code != 0 {
		t.Fatalf("build exit %d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "public", "index.html")); err != nil {
		t.Fatal(err)
	}
	if code := Run([]string{"nope"}); code != 1 {
		t.Fatalf("unknown command exit %d", code)
	}
}
