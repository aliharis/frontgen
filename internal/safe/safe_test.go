package safe

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateOutput(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"content", "layouts", "static", "public"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := ValidateOutput(root, filepath.Join(root, "public")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{root, filepath.Join(root, "content"), filepath.Join(root, "content", "secret"), filepath.Dir(root)} {
		if err := ValidateOutput(root, bad); err == nil {
			t.Fatalf("expected refusal for %s", bad)
		}
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "go.mod"), []byte("module other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ValidateOutput(root, other); err == nil {
		t.Fatal("expected refusal of a directory that contains go.mod")
	}
}

func TestResolveRejectsEscape(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "content"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(root, "content/../../etc/passwd"); err == nil {
		t.Fatal("expected escape to fail")
	}
	if _, err := Resolve(root, "/etc/passwd"); err == nil {
		t.Fatal("expected absolute path to fail")
	}
	got, err := Resolve(root, "content/hello.md")
	if err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(real, "content", "hello.md")
	if got != want {
		t.Fatalf("resolved %s, want %s", got, want)
	}
}
