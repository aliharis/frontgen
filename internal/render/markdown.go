package render

import (
	"bytes"
	"html/template"

	"github.com/alecthomas/chroma/v2"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	htmlrenderer "github.com/yuin/goldmark/renderer/html"
)

func newMarkdown() goldmark.Markdown {
	style := chroma.MustNewStyle("workshop", chroma.StyleEntries{
		chroma.Background:         "bg:#1F4A47 #F5EBD7",
		chroma.Text:               "#F5EBD7",
		chroma.Keyword:            "#E8B23A",
		chroma.KeywordType:        "#E8B23A",
		chroma.Name:               "#F5EBD7",
		chroma.NameFunction:       "#F5EBD7",
		chroma.LiteralString:      "#9CC9C2",
		chroma.LiteralStringAffix: "#9CC9C2",
		chroma.Comment:            "italic #CFE3DE",
		chroma.Operator:           "#F5EBD7",
		chroma.Punctuation:        "#F5EBD7",
		chroma.LiteralNumber:      "#E8B23A",
	})
	return goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			extension.Footnote,
			extension.Typographer,
			highlighting.NewHighlighting(highlighting.WithCustomStyle(style)),
		),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(htmlrenderer.WithUnsafe()),
	)
}

func renderMarkdown(md goldmark.Markdown, src string) (template.HTML, error) {
	var buf bytes.Buffer
	if err := md.Convert([]byte(src), &buf); err != nil {
		return "", err
	}
	return template.HTML(buf.String()), nil
}
