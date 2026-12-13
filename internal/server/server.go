package server

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/aliharis/frontgen/internal/config"
	"github.com/aliharis/frontgen/internal/generator"
	"github.com/fsnotify/fsnotify"
)

// Options selects the project serve should watch.
type Options struct {
	Root          string
	IncludeDrafts bool
}

// Serve builds the site, watches the project, and serves the output.
func Serve(opts Options) error {
	root, err := filepath.Abs(opts.Root)
	if err != nil {
		return err
	}
	if opts.Root == "" {
		root, err = filepath.Abs(".")
		if err != nil {
			return err
		}
	}
	cfg, err := config.Load(filepath.Join(root, "frontgen.yaml"))
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	res, err := generator.Build(generator.Options{Root: root, IncludeDrafts: opts.IncludeDrafts})
	if err != nil {
		return err
	}
	h := newSite(res.Output)
	addr := net.JoinHostPort(cfg.Server.Host, fmt.Sprintf("%d", cfg.Server.Port))
	srv := &http.Server{Addr: addr, Handler: h}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		if err := watch(ctx, root, cfg, opts.IncludeDrafts, h); err != nil && ctx.Err() == nil {
			fmt.Fprintf(os.Stderr, "frontgen: watch: %s\n", err)
		}
	}()

	errc := make(chan error, 1)
	go func() {
		fmt.Printf("serving http://%s/\n", addr)
		if opts.IncludeDrafts {
			fmt.Println("drafts are included")
		}
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errc <- err
		}
	}()

	select {
	case <-ctx.Done():
		shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shut)
	case err := <-errc:
		return err
	}
}

func watch(ctx context.Context, root string, cfg *config.Config, drafts bool, site *site) error {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()
	dirs := []string{
		root,
		config.Path(root, cfg.Directories.Content),
		config.Path(root, cfg.Directories.Layouts),
		config.Path(root, cfg.Directories.Static),
	}
	for _, dir := range dirs {
		if err := addTree(w, dir); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	output := config.Path(root, cfg.Directories.Output)
	var (
		mu    sync.Mutex
		timer *time.Timer
	)
	schedule := func() {
		mu.Lock()
		defer mu.Unlock()
		if timer != nil {
			timer.Stop()
		}
		timer = time.AfterFunc(150*time.Millisecond, func() {
			res, err := generator.Build(generator.Options{Root: root, IncludeDrafts: drafts})
			if err != nil {
				fmt.Fprintf(os.Stderr, "frontgen: rebuild: %s\n", err)
				return
			}
			site.setDir(res.Output)
			site.broadcast()
			fmt.Printf("rebuilt %d pages\n", res.Pages)
		})
	}
	for {
		select {
		case <-ctx.Done():
			mu.Lock()
			if timer != nil {
				timer.Stop()
			}
			mu.Unlock()
			return nil
		case err := <-w.Errors:
			if err != nil {
				fmt.Fprintf(os.Stderr, "frontgen: watch: %s\n", err)
			}
		case ev := <-w.Events:
			if skipEvent(root, output, ev.Name) {
				continue
			}
			if ev.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename) == 0 {
				continue
			}
			if ev.Op&fsnotify.Create != 0 {
				if info, err := os.Stat(ev.Name); err == nil && info.IsDir() {
					_ = addTree(w, ev.Name)
				}
			}
			schedule()
		}
	}
}

func addTree(w *fsnotify.Watcher, dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return w.Add(dir)
	}
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if name != "." && strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return w.Add(p)
		}
		return nil
	})
}

func skipEvent(root, output, name string) bool {
	base := filepath.Base(name)
	if base == ".DS_Store" || strings.HasPrefix(base, ".frontgen-") || strings.HasSuffix(base, ".bak") {
		return true
	}
	if filepath.Clean(name) == filepath.Clean(filepath.Join(root, "frontgen.yaml")) {
		return false
	}
	rel, err := filepath.Rel(root, name)
	if err != nil {
		return true
	}
	rel = filepath.ToSlash(rel)
	if rel == "." || strings.HasPrefix(rel, "../") {
		return true
	}
	outRel, err := filepath.Rel(root, output)
	if err == nil {
		outRel = filepath.ToSlash(outRel)
		if rel == outRel || strings.HasPrefix(rel, outRel+"/") {
			return true
		}
	}
	for _, prefix := range []string{"content", "layouts", "static"} {
		if rel == prefix || strings.HasPrefix(rel, prefix+"/") {
			return false
		}
	}
	return true
}

type site struct {
	mu      sync.Mutex
	dir     string
	clients map[chan struct{}]struct{}
}

func newSite(dir string) *site {
	return &site{dir: dir, clients: map[chan struct{}]struct{}{}}
}

func (s *site) setDir(dir string) {
	s.mu.Lock()
	s.dir = dir
	s.mu.Unlock()
}

func (s *site) directory() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dir
}

func (s *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/__frontgen/reload" {
		s.events(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	clean := path.Clean("/" + r.URL.Path)
	rel := strings.TrimPrefix(clean, "/")
	full := filepath.Join(s.directory(), filepath.FromSlash(rel))
	info, err := os.Stat(full)
	if err == nil && info.IsDir() {
		if !strings.HasSuffix(r.URL.Path, "/") {
			http.Redirect(w, r, clean+"/", http.StatusMovedPermanently)
			return
		}
		full = filepath.Join(full, "index.html")
		info, err = os.Stat(full)
	}
	if err != nil || info.IsDir() {
		s.notFound(w, r)
		return
	}
	b, err := os.ReadFile(full)
	if err != nil {
		s.notFound(w, r)
		return
	}
	ctype := contentType(full)
	if strings.HasPrefix(ctype, "text/html") {
		b = injectReload(b)
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "no-cache")
	if r.Method != http.MethodHead {
		_, _ = w.Write(b)
	}
}

func (s *site) notFound(w http.ResponseWriter, r *http.Request) {
	full := filepath.Join(s.directory(), "404.html")
	b, err := os.ReadFile(full)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	b = injectReload(b)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusNotFound)
	if r.Method != http.MethodHead {
		_, _ = w.Write(b)
	}
}

func (s *site) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming is not supported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	fmt.Fprintf(w, ": ready\n\n")
	flusher.Flush()
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	s.clients[ch] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.clients, ch)
		s.mu.Unlock()
	}()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			fmt.Fprintf(w, "data: reload\n\n")
			flusher.Flush()
		}
	}
}

func (s *site) broadcast() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.clients {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func injectReload(b []byte) []byte {
	const script = `<script>(function(){var es=new EventSource("/__frontgen/reload");es.onmessage=function(){location.reload()};})();</script>`
	if i := bytes.LastIndex(b, []byte("</body>")); i >= 0 {
		out := make([]byte, 0, len(b)+len(script))
		out = append(out, b[:i]...)
		out = append(out, script...)
		out = append(out, b[i:]...)
		return out
	}
	return append(b, script...)
}

func contentType(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".woff2":
		return "font/woff2"
	case ".xml":
		return "application/xml; charset=utf-8"
	case ".txt":
		return "text/plain; charset=utf-8"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	default:
		if t := mime.TypeByExtension(filepath.Ext(path)); t != "" {
			return t
		}
		return "application/octet-stream"
	}
}
