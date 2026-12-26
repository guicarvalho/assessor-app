package letters

import (
	"bytes"
	"html"
	"strings"
	"unicode"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var allowedTags = map[string]bool{
	"p":          true,
	"br":         true,
	"strong":     true,
	"em":         true,
	"ul":         true,
	"ol":         true,
	"li":         true,
	"blockquote": true,
}

var droppedSubtreeTags = map[string]bool{
	"script":   true,
	"style":    true,
	"iframe":   true,
	"object":   true,
	"embed":    true,
	"noscript": true,
	"svg":      true,
	"math":     true,
	"template": true,
	"head":     true,
	"title":    true,
}

var blockTags = map[string]bool{
	"p":          true,
	"div":        true,
	"ul":         true,
	"ol":         true,
	"li":         true,
	"blockquote": true,
	"h1":         true,
	"h2":         true,
	"h3":         true,
	"h4":         true,
	"h5":         true,
	"h6":         true,
	"br":         true,
}

// SanitizeHTML filtra um fragmento HTML mantendo apenas tags permitidas de texto rico e sem atributos.
func SanitizeHTML(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	bodyCtx := &xhtml.Node{
		Type:     xhtml.ElementNode,
		DataAtom: atom.Body,
		Data:     "body",
	}
	nodes, err := xhtml.ParseFragment(strings.NewReader(raw), bodyCtx)
	if err != nil {
		return ""
	}

	var buf bytes.Buffer
	for _, n := range nodes {
		renderSanitized(&buf, n)
	}
	out := strings.TrimSpace(buf.String())
	if PlainText(out) == "" {
		return ""
	}
	return out
}

func renderSanitized(buf *bytes.Buffer, n *xhtml.Node) {
	switch n.Type {
	case xhtml.TextNode:
		buf.WriteString(html.EscapeString(n.Data))
	case xhtml.ElementNode:
		tag := strings.ToLower(n.Data)
		if droppedSubtreeTags[tag] {
			return
		}
		// Normaliza tags comuns geradas por editores contenteditable ou colagem externa.
		switch tag {
		case "b":
			tag = "strong"
		case "i":
			tag = "em"
		case "div":
			if !hasBlockChild(n) {
				tag = "p"
			}
		}

		if tag == "br" {
			buf.WriteString("<br>")
			return
		}
		if allowedTags[tag] {
			buf.WriteByte('<')
			buf.WriteString(tag)
			buf.WriteByte('>')
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				renderSanitized(buf, c)
			}
			buf.WriteString("</")
			buf.WriteString(tag)
			buf.WriteByte('>')
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			renderSanitized(buf, c)
		}
	case xhtml.DocumentNode:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			renderSanitized(buf, c)
		}
	}
}

func hasBlockChild(n *xhtml.Node) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == xhtml.ElementNode && blockTags[strings.ToLower(c.Data)] && strings.ToLower(c.Data) != "br" {
			return true
		}
	}
	return false
}

// PlainText extrai o texto plano normalizado de um fragmento HTML para validação de vazio e resumo.
func PlainText(rawHTML string) string {
	if strings.TrimSpace(rawHTML) == "" {
		return ""
	}
	bodyCtx := &xhtml.Node{
		Type:     xhtml.ElementNode,
		DataAtom: atom.Body,
		Data:     "body",
	}
	nodes, err := xhtml.ParseFragment(strings.NewReader(rawHTML), bodyCtx)
	if err != nil {
		return ""
	}

	var b strings.Builder
	for _, n := range nodes {
		extractPlainText(&b, n)
	}
	return normalizeWhitespace(b.String())
}

func extractPlainText(b *strings.Builder, n *xhtml.Node) {
	switch n.Type {
	case xhtml.TextNode:
		b.WriteString(n.Data)
	case xhtml.ElementNode:
		tag := strings.ToLower(n.Data)
		if droppedSubtreeTags[tag] {
			return
		}
		if blockTags[tag] {
			b.WriteByte(' ')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			extractPlainText(b, c)
		}
		if blockTags[tag] {
			b.WriteByte(' ')
		}
	case xhtml.DocumentNode:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			extractPlainText(b, c)
		}
	}
}

func normalizeWhitespace(s string) string {
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || r == '\u00a0'
	})
	return strings.Join(fields, " ")
}
