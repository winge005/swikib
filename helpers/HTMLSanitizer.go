package helpers

import (
	"strings"

	"github.com/gomarkdown/markdown"
	mdhtml "github.com/gomarkdown/markdown/html"
	"github.com/gomarkdown/markdown/parser"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var allowedHTMLTags = map[string]struct{}{
	"a": {}, "abbr": {}, "b": {}, "blockquote": {}, "br": {}, "caption": {},
	"code": {}, "del": {}, "details": {}, "div": {}, "em": {}, "figcaption": {},
	"figure": {}, "h1": {}, "h2": {}, "h3": {}, "h4": {}, "h5": {}, "h6": {},
	"hr": {}, "i": {}, "img": {}, "ins": {}, "kbd": {}, "li": {}, "mark": {},
	"ol": {}, "p": {}, "pre": {}, "q": {}, "s": {}, "small": {}, "span": {},
	"strong": {}, "sub": {}, "summary": {}, "sup": {}, "table": {}, "tbody": {},
	"td": {}, "tfoot": {}, "th": {}, "thead": {}, "tr": {}, "u": {}, "ul": {},
}

var droppedHTMLTags = map[string]struct{}{
	"applet": {}, "audio": {}, "base": {}, "body": {}, "button": {}, "canvas": {},
	"embed": {}, "form": {}, "frame": {}, "frameset": {}, "head": {}, "html": {},
	"iframe": {}, "input": {}, "link": {}, "math": {}, "meta": {}, "noframes": {},
	"noscript": {}, "object": {}, "optgroup": {}, "option": {}, "script": {},
	"select": {}, "source": {}, "style": {}, "svg": {}, "template": {},
	"textarea": {}, "title": {}, "track": {}, "video": {},
}

func RenderMarkdown(content string) string {
	flags := mdhtml.CommonFlags | mdhtml.HrefTargetBlank | mdhtml.Safelink | mdhtml.NoopenerLinks | mdhtml.NoreferrerLinks
	renderer := mdhtml.NewRenderer(mdhtml.RendererOptions{Flags: flags})
	renderer.IsSafeURLOverride = func(url []byte) bool {
		if len(url) == 0 {
			return false
		}
		return parser.IsSafeURL(url)
	}
	return SanitizeHTML(string(markdown.ToHTML([]byte(content), nil, renderer)))
}

func SanitizeHTML(source string) string {
	context := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := html.ParseFragment(strings.NewReader(source), context)
	if err != nil {
		return html.EscapeString(source)
	}

	root := &html.Node{Type: html.DocumentNode}
	for _, node := range nodes {
		appendSanitizedHTMLNode(root, node)
	}

	var out strings.Builder
	if err := html.Render(&out, root); err != nil {
		return html.EscapeString(source)
	}
	return out.String()
}

func appendSanitizedHTMLNode(parent, node *html.Node) {
	switch node.Type {
	case html.TextNode:
		if node.Data != "" {
			parent.AppendChild(&html.Node{Type: html.TextNode, Data: node.Data})
		}
	case html.ElementNode:
		tag := strings.ToLower(node.Data)
		if _, drop := droppedHTMLTags[tag]; drop {
			return
		}
		if _, allowed := allowedHTMLTags[tag]; !allowed {
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				appendSanitizedHTMLNode(parent, child)
			}
			return
		}

		clean := &html.Node{Type: html.ElementNode, Data: tag, DataAtom: atom.Lookup([]byte(tag))}
		clean.Attr = sanitizeHTMLAttrs(tag, node.Attr)
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			appendSanitizedHTMLNode(clean, child)
		}
		parent.AppendChild(clean)
	}
}

func sanitizeHTMLAttrs(tag string, attrs []html.Attribute) []html.Attribute {
	clean := make([]html.Attribute, 0, len(attrs))
	seen := make(map[string]struct{}, len(attrs))

	for _, attr := range attrs {
		if attr.Namespace != "" {
			continue
		}
		key := strings.ToLower(attr.Key)
		if !isAllowedHTMLAttribute(tag, key) {
			continue
		}
		value, ok := sanitizeHTMLAttributeValue(tag, key, attr.Val)
		if !ok {
			continue
		}
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		clean = append(clean, html.Attribute{Key: key, Val: value})
	}

	if tag == "a" {
		for _, attr := range clean {
			if attr.Key == "target" && attr.Val == "_blank" {
				clean = append(clean, html.Attribute{Key: "rel", Val: "noopener noreferrer"})
				break
			}
		}
	}
	return clean
}

func isAllowedHTMLAttribute(tag, key string) bool {
	switch key {
	case "class", "id", "title":
		return true
	}
	switch tag {
	case "a":
		return key == "href" || key == "target"
	case "img":
		return key == "src" || key == "alt" || key == "width" || key == "height"
	case "td", "th":
		return key == "colspan" || key == "rowspan" || key == "align"
	case "p", "div":
		return key == "align"
	case "ol":
		return key == "start"
	}
	return false
}

func sanitizeHTMLAttributeValue(tag, key, value string) (string, bool) {
	switch key {
	case "href", "src":
		return sanitizeHTMLURL(value)
	case "id":
		if value == "" || !isSafeHTMLToken(value, "_-:.") {
			return "", false
		}
		return value, true
	case "align":
		value = strings.ToLower(strings.TrimSpace(value))
		switch value {
		case "left", "right", "center", "justify":
			return value, true
		}
		return "", false
	case "target":
		if value == "_blank" {
			return value, true
		}
		return "", false
	case "width", "height", "colspan", "rowspan", "start":
		value = strings.TrimSpace(value)
		if value == "" {
			return "", false
		}
		for _, r := range value {
			if r < '0' || r > '9' {
				return "", false
			}
		}
		return value, true
	default:
		return value, true
	}
}

func sanitizeHTMLURL(raw string) (string, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", false
	}

	compact := strings.Map(func(r rune) rune {
		if r <= 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, value)
	lower := strings.ToLower(compact)

	if strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:") ||
		strings.HasPrefix(lower, "tel:") {
		return value, true
	}

	if idx := strings.IndexByte(lower, ':'); idx >= 0 {
		if sep := strings.IndexAny(lower, "/?#"); sep == -1 || idx < sep {
			return "", false
		}
	}
	return value, true
}

func isSafeHTMLToken(value, extra string) bool {
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			continue
		}
		if strings.ContainsRune(extra, r) {
			continue
		}
		return false
	}
	return true
}
