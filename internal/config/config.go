package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config is a frontgen project configuration. Missing values keep their defaults.
type Config struct {
	Site        Site        `yaml:"site"`
	Directories Directories `yaml:"directories"`
	Server      Listen      `yaml:"server"`
	Studio      Listen      `yaml:"studio"`
	Build       Build       `yaml:"build"`
	Menu        []Link      `yaml:"menu"`
	Profiles    []Profile   `yaml:"profiles"`
}

// Site is the information templates and feeds print about the site.
type Site struct {
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
	BaseURL     string `yaml:"baseURL"`
	Language    string `yaml:"language"`
	Author      string `yaml:"author"`
	Tagline     string `yaml:"tagline"`
	Email       string `yaml:"email"`
}

// Directories are project paths, relative to the project root unless absolute.
type Directories struct {
	Content string `yaml:"content"`
	Layouts string `yaml:"layouts"`
	Static  string `yaml:"static"`
	Output  string `yaml:"output"`
}

// Listen is a host and port for serve or studio.
type Listen struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
}

// Build holds production build options.
type Build struct {
	IncludeDrafts bool `yaml:"includeDrafts"`
}

// Link is a navigation item.
type Link struct {
	Name string `yaml:"name"`
	URL  string `yaml:"url"`
}

// Profile is an external profile shown as a stamp.
type Profile struct {
	Kicker string `yaml:"kicker"`
	Name   string `yaml:"name"`
	URL    string `yaml:"url"`
	Tone   string `yaml:"tone"`
}

// Defaults returns a configuration that works with no file at all.
func Defaults() *Config {
	return &Config{
		Site: Site{
			Title:    "Site",
			Language: "en",
		},
		Directories: Directories{
			Content: "content",
			Layouts: "layouts",
			Static:  "static",
			Output:  "public",
		},
		Server: Listen{Host: "127.0.0.1", Port: 8080},
		Studio: Listen{Host: "127.0.0.1", Port: 8081},
	}
}

// Load reads a YAML config file and fills anything it omits.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg := Defaults()
	if err := yaml.Unmarshal(b, cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	cfg.Apply()
	return cfg, nil
}

// Apply fills empty fields. Call it after changing a loaded config.
func (c *Config) Apply() {
	if c.Site.Language == "" {
		c.Site.Language = "en"
	}
	if c.Site.Title == "" {
		c.Site.Title = "Site"
	}
	c.Site.BaseURL = strings.TrimRight(strings.TrimSpace(c.Site.BaseURL), "/")
	if c.Directories.Content == "" {
		c.Directories.Content = "content"
	}
	if c.Directories.Layouts == "" {
		c.Directories.Layouts = "layouts"
	}
	if c.Directories.Static == "" {
		c.Directories.Static = "static"
	}
	if c.Directories.Output == "" {
		c.Directories.Output = "public"
	}
	if c.Server.Host == "" {
		c.Server.Host = "127.0.0.1"
	}
	if c.Server.Port == 0 {
		c.Server.Port = 8080
	}
	if c.Studio.Host == "" {
		c.Studio.Host = "127.0.0.1"
	}
	if c.Studio.Port == 0 {
		c.Studio.Port = 8081
	}
}

// Path joins root with a configured directory.
func Path(root, dir string) string {
	if filepath.IsAbs(dir) {
		return dir
	}
	return filepath.Join(root, dir)
}
