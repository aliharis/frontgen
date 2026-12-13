package studio

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/aliharis/frontgen/internal/config"
	"github.com/aliharis/frontgen/internal/content"
	"github.com/aliharis/frontgen/internal/generator"
	"github.com/aliharis/frontgen/internal/safe"
)

//go:embed all:ui
var ui embed.FS

// Options configures the studio process.
type Options struct {
	Root string
	Open bool
}

// Server is the local editing API and its page.
type Server struct {
	root    string
	cfg     *config.Config
	content string
	static  string
	handler http.Handler
}

// Open loads a project and builds the studio handler. It does not listen.
func Open(root string) (*Server, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	cfg, err := config.Load(filepath.Join(abs, "frontgen.yaml"))
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	s := &Server{
		root:    abs,
		cfg:     cfg,
		content: config.Path(abs, cfg.Directories.Content),
		static:  config.Path(abs, cfg.Directories.Static),
	}
	s.handler = s.routes()
	return s, nil
}

// Handler is the studio HTTP handler.
func (s *Server) Handler() http.Handler { return s.handler }

// Serve listens on the loopback studio address.
func Serve(opts Options) error {
	s, err := Open(opts.Root)
	if err != nil {
		return err
	}
	host := s.cfg.Studio.Host
	if !loopbackName(host) {
		host = "127.0.0.1"
	}
	addr := net.JoinHostPort(host, fmt.Sprintf("%d", s.cfg.Studio.Port))
	srv := &http.Server{Addr: addr, Handler: s.handler}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	url := "http://" + ln.Addr().String() + "/"
	fmt.Println("studio at", url)
	if opts.Open {
		go openBrowser(url)
	}
	errc := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			errc <- err
		}
	}()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case <-ctx.Done():
		shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shut)
	case err := <-errc:
		return err
	}
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/tree", s.tree)
	mux.HandleFunc("GET /api/file", s.readFile)
	mux.HandleFunc("PUT /api/file", s.writeFile)
	mux.HandleFunc("POST /api/file", s.createFile)
	mux.HandleFunc("DELETE /api/file", s.deleteFile)
	mux.HandleFunc("POST /api/rewrite", s.rewrite)
	mux.HandleFunc("POST /api/rename", s.rename)
	mux.HandleFunc("POST /api/upload", s.upload)
	mux.HandleFunc("POST /api/build", s.build)
	mux.HandleFunc("GET /preview", s.preview)
	mux.HandleFunc("POST /api/preview", s.preview)
	files := http.FileServer(http.Dir(s.static))
	for _, prefix := range []string{"/css/", "/js/", "/fonts/", "/images/"} {
		mux.Handle(prefix, files)
	}
	mux.Handle("/favicon.svg", files)
	sub, err := fs.Sub(ui, "ui")
	if err != nil {
		panic(err)
	}
	mux.Handle("/", http.FileServer(http.FS(sub)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !loopbackHost(r.Host) {
			http.Error(w, "studio is only available on localhost", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) guard(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("X-Frontgen") != "1" {
		http.Error(w, "missing X-Frontgen header", http.StatusForbidden)
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || !strings.EqualFold(u.Host, r.Host) {
			http.Error(w, "origin rejected", http.StatusForbidden)
			return false
		}
	}
	if r.Method == http.MethodDelete {
		return true
	}
	ct := r.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "application/json") && !strings.HasPrefix(ct, "multipart/form-data") {
		http.Error(w, "unsupported content type", http.StatusUnsupportedMediaType)
		return false
	}
	return true
}

func (s *Server) tree(w http.ResponseWriter, r *http.Request) {
	pages, err := content.Load(s.content)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	type node struct {
		Path  string `json:"path"`
		Title string `json:"title"`
		Draft bool   `json:"draft"`
		Index bool   `json:"index"`
	}
	out := make([]node, 0, len(pages))
	for _, p := range pages {
		out = append(out, node{
			Path:  "content/" + p.RelPath,
			Title: p.Title,
			Draft: p.Draft,
			Index: p.IsIndex,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": out})
}

func (s *Server) readFile(w http.ResponseWriter, r *http.Request) {
	abs, rel, err := s.contentFile(r.URL.Query().Get("path"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	page, err := content.Parse(strings.TrimPrefix(rel, "content/"), abs, b)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":  rel,
		"hash":  hashBytes(b),
		"raw":   string(b),
		"meta":  page.Meta(),
		"title": page.Title,
		"draft": page.Draft,
	})
}

func (s *Server) writeFile(w http.ResponseWriter, r *http.Request) {
	if !s.guard(w, r) {
		return
	}
	var req struct {
		Path string `json:"path"`
		Hash string `json:"hash"`
		Raw  string `json:"raw"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	abs, rel, err := s.contentFile(req.Path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	current, err := os.ReadFile(abs)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if hashBytes(current) != req.Hash {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": "changed on disk",
			"hash":  hashBytes(current),
		})
		return
	}
	if err := content.ValidateRaw(req.Raw); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := atomicWrite(abs, []byte(req.Raw)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": rel, "hash": hashBytes([]byte(req.Raw))})
}

func (s *Server) createFile(w http.ResponseWriter, r *http.Request) {
	if !s.guard(w, r) {
		return
	}
	var req struct {
		Path  string `json:"path"`
		Title string `json:"title"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	rel, err := cleanRel(req.Path)
	if err != nil || !strings.HasPrefix(rel, "content/") || !strings.HasSuffix(rel, ".md") {
		http.Error(w, "path must be a Markdown file under content/", http.StatusBadRequest)
		return
	}
	if err := os.MkdirAll(filepath.Dir(filepath.Join(s.root, filepath.FromSlash(rel))), 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	abs, rel, err := s.contentFile(rel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if _, err := os.Lstat(abs); err == nil {
		http.Error(w, "file already exists", http.StatusConflict)
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(rel), ".md")
	}
	raw := "---\ntitle: " + yamlString(title) + "\ndraft: true\n---\n\n"
	if err := atomicWrite(abs, []byte(raw)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"path": rel, "hash": hashBytes([]byte(raw))})
}

func (s *Server) deleteFile(w http.ResponseWriter, r *http.Request) {
	if !s.guard(w, r) {
		return
	}
	if r.URL.Query().Get("confirm") != "1" {
		http.Error(w, "confirm=1 is required", http.StatusBadRequest)
		return
	}
	abs, _, err := s.insideContent(r.URL.Query().Get("path"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	contentRoot, err := filepath.EvalSymlinks(s.content)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if abs == contentRoot {
		http.Error(w, "refusing to delete the content directory", http.StatusBadRequest)
		return
	}
	info, err := os.Lstat(abs)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if info.IsDir() {
		ok, err := dirHasMarkdown(abs)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !ok {
			http.Error(w, "refusing to delete a directory with no Markdown files", http.StatusBadRequest)
			return
		}
		if err := os.RemoveAll(abs); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	} else if err := os.Remove(abs); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) rewrite(w http.ResponseWriter, r *http.Request) {
	if !s.guard(w, r) {
		return
	}
	var req struct {
		Raw  string       `json:"raw"`
		Meta content.Meta `json:"meta"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	out, err := content.Rewrite(req.Raw, req.Meta)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"raw": out})
}

func (s *Server) rename(w http.ResponseWriter, r *http.Request) {
	if !s.guard(w, r) {
		return
	}
	var req struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	from, _, err := s.insideContent(req.From)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	toRel, err := cleanRel(req.To)
	if err != nil || !strings.HasPrefix(toRel, "content/") {
		http.Error(w, "destination must stay inside content/", http.StatusBadRequest)
		return
	}
	if err := os.MkdirAll(filepath.Dir(filepath.Join(s.root, filepath.FromSlash(toRel))), 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	to, toRel, err := s.insideContent(toRel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if _, err := os.Lstat(to); err == nil {
		http.Error(w, "destination already exists", http.StatusConflict)
		return
	}
	if err := os.Rename(from, to); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": toRel})
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	if !s.guard(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20+4096)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		http.Error(w, "upload is limited to 8MB", http.StatusBadRequest)
		return
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "file is required", http.StatusBadRequest)
		return
	}
	defer f.Close()
	name, err := imageName(hdr.Filename)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	buf, err := io.ReadAll(io.LimitReader(f, 8<<20+1))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(buf) > 8<<20 {
		http.Error(w, "upload is limited to 8MB", http.StatusBadRequest)
		return
	}
	if err := sniffImage(name, buf); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	dir := filepath.Join(s.static, "images")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	target := filepath.Join(dir, name)
	for i := 2; ; i++ {
		if _, err := os.Lstat(target); os.IsNotExist(err) {
			break
		}
		ext := filepath.Ext(name)
		target = filepath.Join(dir, strings.TrimSuffix(name, ext)+fmt.Sprintf("-%d", i)+ext)
	}
	if err := atomicWrite(target, buf); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"url": "/images/" + filepath.Base(target)})
}

func (s *Server) build(w http.ResponseWriter, r *http.Request) {
	if !s.guard(w, r) {
		return
	}
	res, err := generator.Build(generator.Options{Root: s.root, IncludeDrafts: false})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pages": res.Pages, "output": res.Output})
}

func (s *Server) preview(w http.ResponseWriter, r *http.Request) {
	rel := r.URL.Query().Get("path")
	var overlay []byte
	if r.Method == http.MethodPost {
		if !s.guard(w, r) {
			return
		}
		var req struct {
			Path string `json:"path"`
			Raw  string `json:"raw"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		rel = req.Path
		overlay = []byte(req.Raw)
	}
	clean, err := cleanRel(rel)
	if err != nil || !strings.HasPrefix(clean, "content/") || !strings.HasSuffix(clean, ".md") {
		http.Error(w, "path must be a Markdown file under content/", http.StatusBadRequest)
		return
	}
	if overlay == nil {
		if _, err := safe.Resolve(s.root, clean); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	buf, err := generator.Render(generator.Options{Root: s.root}, strings.TrimPrefix(clean, "content/"), overlay)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf)
}

func (s *Server) contentFile(rel string) (string, string, error) {
	abs, clean, err := s.insideContent(rel)
	if err != nil {
		return "", "", err
	}
	if !strings.HasSuffix(clean, ".md") {
		return "", "", fmt.Errorf("path must be a Markdown file")
	}
	return abs, clean, nil
}

func (s *Server) insideContent(rel string) (string, string, error) {
	clean, err := cleanRel(rel)
	if err != nil {
		return "", "", err
	}
	if clean != "content" && !strings.HasPrefix(clean, "content/") {
		return "", "", fmt.Errorf("path must stay inside content/")
	}
	abs, err := safe.Resolve(s.root, clean)
	if err != nil {
		return "", "", err
	}
	root, err := filepath.EvalSymlinks(s.content)
	if err != nil {
		return "", "", err
	}
	if abs != root && !safe.HasPrefix(abs, root) {
		return "", "", fmt.Errorf("path must stay inside content/")
	}
	return abs, clean, nil
}

func cleanRel(rel string) (string, error) {
	rel = strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(rel)), "/")
	if rel == "" || strings.Contains(rel, "\x00") || filepath.IsAbs(rel) {
		return "", fmt.Errorf("invalid path")
	}
	clean := path.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("invalid path")
	}
	return clean, nil
}

func dirHasMarkdown(dir string) (bool, error) {
	found := false
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.EqualFold(filepath.Ext(d.Name()), ".md") {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found, err
}

func atomicWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".frontgen-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func hashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func yamlString(s string) string {
	if s == "" || strings.ContainsAny(s, ":#{}[]&*!|>'\"%@`\n") {
		return strconvQuote(s)
	}
	return s
}

func strconvQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func imageName(name string) (string, error) {
	base := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	base = strings.TrimSpace(base)
	if base == "" || base == "." || strings.Contains(base, "..") {
		return "", fmt.Errorf("invalid file name")
	}
	ext := strings.ToLower(filepath.Ext(base))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg":
	default:
		return "", fmt.Errorf("images must be jpg, png, gif, webp, or svg")
	}
	return base, nil
}

func sniffImage(name string, b []byte) error {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == ".svg" {
		s := strings.ToLower(string(b))
		if !strings.Contains(s, "<svg") {
			return fmt.Errorf("file is not an SVG")
		}
		return nil
	}
	if len(b) < 12 {
		return fmt.Errorf("file is not an image")
	}
	switch ext {
	case ".png":
		if string(b[:8]) != "\x89PNG\r\n\x1a\n" {
			return fmt.Errorf("file is not a PNG")
		}
	case ".jpg", ".jpeg":
		if b[0] != 0xff || b[1] != 0xd8 {
			return fmt.Errorf("file is not a JPEG")
		}
	case ".gif":
		if !strings.HasPrefix(string(b), "GIF8") {
			return fmt.Errorf("file is not a GIF")
		}
	case ".webp":
		if string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
			return fmt.Errorf("file is not a WebP")
		}
	}
	return nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func loopbackHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	return loopbackName(host)
}

func loopbackName(host string) bool {
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
