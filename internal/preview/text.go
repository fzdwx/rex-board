package preview

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"html/template"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
)

var markdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
)

// Limit expansion from repeated Markdown references and syntax highlighting.
type renderedText struct{ buffer bytes.Buffer }

func (out *renderedText) Write(p []byte) (int, error) {
	if out.buffer.Len()+len(p) > 4<<20 {
		return 0, io.ErrShortWrite
	}
	return out.buffer.Write(p)
}

func (doc *document) renderText(data []byte) {
	doc.Kind = "text"
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	const maxText = 2 << 20
	if len(data) > maxText {
		doc.Partial = true
		end := maxText
		for !utf8.RuneStart(data[end]) {
			end--
		}
		data = data[:end]
	}
	doc.Content = string(data)
	if doc.Partial {
		return
	}
	ext := strings.ToLower(filepath.Ext(doc.Name))
	var out renderedText
	switch ext {
	case ".md", ".markdown", ".mdown", ".mkd":
		// Goldmark escapes code and suppresses raw HTML and dangerous URLs.
		if len(data) <= 512<<10 && markdown.Convert(data, &out) == nil {
			doc.Kind, doc.Rendered = "markdown", template.HTML(out.buffer.String())
		}
	case ".csv", ".tsv":
		doc.readTable(data, ext == ".tsv")
	case ".json", ".geojson", ".ipynb":
		doc.readJSON(data)
	default:
		trimmed := bytes.TrimSpace(data)
		if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid(data) {
			doc.readJSON(data)
			return
		}
		if len(data) > 128<<10 || ext == ".txt" || ext == ".html" || ext == ".htm" {
			return
		}
		lexer := lexers.Match(doc.Name)
		if lexer == nil {
			return
		}
		tokens, err := chroma.Coalesce(lexer).Tokenise(nil, doc.Content)
		formatter := chromahtml.New(chromahtml.WithClasses(true), chromahtml.WithLineNumbers(true))
		if err == nil && formatter.Format(&out, styles.Fallback, tokens) == nil {
			doc.Kind, doc.Rendered = "code", template.HTML(out.buffer.String())
		}
	}
}

func (doc *document) readTable(data []byte, tsv bool) {
	reader := csv.NewReader(bytes.NewReader(data))
	if tsv {
		reader.Comma = '\t'
	}
	var rows [][]string
	cells := 0
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(row) > 200 {
			return
		}
		cells += len(row)
		if len(rows) == 1000 || cells > 20000 {
			doc.Partial = true
			break
		}
		rows = append(rows, row)
	}
	if len(rows) > 0 {
		doc.Kind, doc.Rows = "table", rows
	}
}
