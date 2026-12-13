package content

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Rewrite updates the form fields of a Markdown file and leaves every other
// front-matter key, and the body, as they were.
func Rewrite(src string, meta Meta) (string, error) {
	if !utf8.ValidString(src) {
		return "", fmt.Errorf("content is not valid UTF-8")
	}
	if meta.Date != "" {
		if _, err := time.Parse("2006-01-02", meta.Date); err != nil {
			return "", fmt.Errorf("date must be YYYY-MM-DD")
		}
	}
	matter, body, has := SplitMatter(src)
	if !has {
		body = src
	}
	var doc yaml.Node
	if has && strings.TrimSpace(matter) != "" {
		if err := yaml.Unmarshal([]byte(matter), &doc); err != nil {
			return "", fmt.Errorf("front matter: %w", err)
		}
	}
	mapping := ensureMapping(&doc)

	setString(mapping, "title", meta.Title)
	setOptional(mapping, "description", meta.Description)
	setOptional(mapping, "date", meta.Date)
	if meta.Draft {
		setNode(mapping, "draft", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"})
	} else {
		deleteKey(mapping, "draft")
	}
	tags := make([]string, 0, len(meta.Tags))
	for _, t := range meta.Tags {
		t = strings.TrimSpace(t)
		if t != "" {
			tags = append(tags, t)
		}
	}
	if len(tags) == 0 {
		deleteKey(mapping, "tags")
	} else {
		seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, t := range tags {
			seq.Content = append(seq.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: t})
		}
		setNode(mapping, "tags", seq)
	}
	setOptional(mapping, "slug", meta.Slug)
	setOptional(mapping, "layout", meta.Layout)
	setOptional(mapping, "cover", meta.Cover)
	if meta.Weight == nil {
		deleteKey(mapping, "weight")
	} else {
		setNode(mapping, "weight", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(*meta.Weight)})
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(mapping); err != nil {
		return "", err
	}
	if err := enc.Close(); err != nil {
		return "", err
	}
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	return "---\n" + buf.String() + "---\n" + body, nil
}

// ValidateRaw checks that a whole-file edit is UTF-8 and that any front matter parses.
func ValidateRaw(src string) error {
	if !utf8.ValidString(src) {
		return fmt.Errorf("content is not valid UTF-8")
	}
	matter, _, has := SplitMatter(src)
	if !has || strings.TrimSpace(matter) == "" {
		return nil
	}
	var n yaml.Node
	if err := yaml.Unmarshal([]byte(matter), &n); err != nil {
		return fmt.Errorf("front matter: %w", err)
	}
	return nil
}

func ensureMapping(doc *yaml.Node) *yaml.Node {
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 && doc.Content[0].Kind == yaml.MappingNode {
		return doc.Content[0]
	}
	if doc.Kind == yaml.MappingNode {
		return doc
	}
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
}

func setOptional(m *yaml.Node, key, value string) {
	if strings.TrimSpace(value) == "" {
		deleteKey(m, key)
		return
	}
	setString(m, key, value)
}

func setString(m *yaml.Node, key, value string) {
	setNode(m, key, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value})
}

func setNode(m *yaml.Node, key string, val *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = val
			return
		}
	}
	m.Content = append(m.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		val,
	)
}

func deleteKey(m *yaml.Node, key string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content = append(m.Content[:i], m.Content[i+2:]...)
			return
		}
	}
}
