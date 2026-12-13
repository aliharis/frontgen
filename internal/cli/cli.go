package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/aliharis/frontgen/internal/config"
	"github.com/aliharis/frontgen/internal/generator"
	"github.com/aliharis/frontgen/internal/server"
	"github.com/aliharis/frontgen/internal/studio"
)

// Run executes one frontgen command. It returns a process exit code.
func Run(args []string) int {
	if err := dispatch(args); err != nil {
		var exit *exitError
		if errors.As(err, &exit) {
			fmt.Fprintf(os.Stderr, "frontgen: %s\n", exit.err)
			return exit.code
		}
		fmt.Fprintf(os.Stderr, "frontgen: %s\n", err)
		return 2
	}
	return 0
}

type exitError struct {
	err  error
	code int
}

func (e *exitError) Error() string { return e.err.Error() }
func (e *exitError) Unwrap() error { return e.err }

func userErr(format string, args ...any) error {
	return &exitError{err: fmt.Errorf(format, args...), code: 1}
}

func opErr(err error) error {
	if err == nil {
		return nil
	}
	var exit *exitError
	if errors.As(err, &exit) {
		return err
	}
	return &exitError{err: err, code: 2}
}

func dispatch(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(os.Stdout, usage)
		return nil
	}
	switch args[0] {
	case "init":
		return cmdInit(args[1:])
	case "build":
		return cmdBuild(args[1:])
	case "serve":
		return cmdServe(args[1:])
	case "studio":
		return cmdStudio(args[1:])
	default:
		return userErr("unknown command %q\n\n%s", args[0], usage)
	}
}

const usage = `frontgen is a static site generator.

Usage:
  frontgen init [dir]
  frontgen build [--root dir] [--drafts]
  frontgen serve [--root dir] [--no-drafts]
  frontgen studio [--root dir] [--no-open]

init scaffolds a blank site. build writes the output directory.
serve rebuilds on change and includes drafts. studio edits content
on localhost. Exit 0 on success, 1 on a user error, 2 on a failure
while building or serving.
`

func cmdInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return userErr("%s", err)
	}
	dir := "."
	if tail := fs.Args(); len(tail) == 1 {
		dir = tail[0]
	} else if len(tail) > 1 {
		return userErr("init accepts one directory")
	}
	if err := scaffold(dir); err != nil {
		return userErr("%s", err)
	}
	fmt.Printf("created a frontgen site in %s\n", dir)
	return nil
}

func scaffold(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	empty, err := dirEmpty(dir)
	if err != nil {
		return err
	}
	if !empty {
		return fmt.Errorf("%s is not empty", dir)
	}
	return fs.WalkDir(starter, "starter", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(p, "starter")
		rel = strings.TrimPrefix(rel, "/")
		if rel == "" {
			return nil
		}
		target := filepath.Join(dir, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := starter.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
}

func dirEmpty(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		if e.Name() == ".DS_Store" {
			continue
		}
		return false, nil
	}
	return true, nil
}

func cmdBuild(args []string) error {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("root", ".", "project directory")
	drafts := fs.Bool("drafts", false, "include drafts")
	if err := fs.Parse(args); err != nil {
		return userErr("%s", err)
	}
	if len(fs.Args()) > 0 {
		return userErr("unexpected arguments")
	}
	include := *drafts
	if !include {
		cfg, err := config.Load(filepath.Join(*root, "frontgen.yaml"))
		if err != nil {
			return userErr("load config: %s", err)
		}
		include = cfg.Build.IncludeDrafts
	}
	res, err := generator.Build(generator.Options{Root: *root, IncludeDrafts: include})
	if err != nil {
		return opErr(err)
	}
	fmt.Printf("built %d pages → %s\n", res.Pages, res.Output)
	return nil
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("root", ".", "project directory")
	noDrafts := fs.Bool("no-drafts", false, "exclude drafts")
	if err := fs.Parse(args); err != nil {
		return userErr("%s", err)
	}
	if len(fs.Args()) > 0 {
		return userErr("unexpected arguments")
	}
	if err := server.Serve(server.Options{Root: *root, IncludeDrafts: !*noDrafts}); err != nil {
		return opErr(err)
	}
	return nil
}

func cmdStudio(args []string) error {
	fs := flag.NewFlagSet("studio", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("root", ".", "project directory")
	noOpen := fs.Bool("no-open", false, "do not open a browser")
	if err := fs.Parse(args); err != nil {
		return userErr("%s", err)
	}
	if len(fs.Args()) > 0 {
		return userErr("unexpected arguments")
	}
	if err := studio.Serve(studio.Options{Root: *root, Open: !*noOpen}); err != nil {
		return opErr(err)
	}
	return nil
}
