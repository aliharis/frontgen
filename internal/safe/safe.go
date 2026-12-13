package safe

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// ValidateOutput refuses to delete a directory that could be source, the
// project itself, or another Go module.
func ValidateOutput(projectRoot, output string) error {
	root, err := filepath.Abs(projectRoot)
	if err != nil {
		return err
	}
	out, err := filepath.Abs(output)
	if err != nil {
		return err
	}
	root = filepath.Clean(root)
	out = filepath.Clean(out)

	if out == root {
		return fmt.Errorf("refusing to use %s as output: it is the project root", out)
	}
	relToRoot, err := filepath.Rel(out, root)
	if err != nil {
		return err
	}
	if relToRoot == "." || !isDotDot(relToRoot) {
		return fmt.Errorf("refusing to use %s as output: it contains the project", out)
	}
	for _, name := range []string{"content", "layouts", "static"} {
		forbidden := filepath.Join(root, name)
		if out == forbidden || inside(forbidden, out) {
			return fmt.Errorf("refusing to use %s as output: it is inside %s", out, name)
		}
	}
	if info, err := os.Lstat(out); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to use %s as output: it is a symlink", out)
	}
	if _, err := os.Stat(filepath.Join(out, "go.mod")); err == nil {
		return fmt.Errorf("refusing to delete %s: it contains go.mod", out)
	}
	return nil
}

// Resolve turns a slash-separated relative path into an absolute path that
// stays inside root, including after symlink evaluation.
func Resolve(root, rel string) (string, error) {
	if rel == "" || strings.Contains(rel, "\x00") {
		return "", fmt.Errorf("invalid path")
	}
	rel = strings.TrimPrefix(filepath.ToSlash(rel), "/")
	if rel == "" || filepath.IsAbs(rel) {
		return "", fmt.Errorf("invalid path")
	}
	cleaned := path.Clean(rel)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("invalid path")
	}

	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	rootReal, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return "", err
	}
	full := filepath.Join(rootReal, filepath.FromSlash(cleaned))
	if _, err := os.Lstat(full); err == nil {
		real, err := filepath.EvalSymlinks(full)
		if err != nil {
			return "", err
		}
		if !inside(rootReal, real) && real != rootReal {
			return "", fmt.Errorf("path escapes the project")
		}
		return real, nil
	}
	parent := filepath.Dir(full)
	realParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", fmt.Errorf("parent directory not found")
	}
	if !inside(rootReal, realParent) && realParent != rootReal {
		return "", fmt.Errorf("path escapes the project")
	}
	return filepath.Join(realParent, filepath.Base(full)), nil
}

// HasPrefix reports whether rel is prefix or a path beneath it.
func HasPrefix(rel, prefix string) bool {
	rel = path.Clean(strings.TrimPrefix(filepath.ToSlash(rel), "/"))
	prefix = path.Clean(strings.TrimPrefix(filepath.ToSlash(prefix), "/"))
	return rel == prefix || strings.HasPrefix(rel, prefix+"/")
}

func inside(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	if rel == "." {
		return false
	}
	return !isDotDot(rel)
}

func isDotDot(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
