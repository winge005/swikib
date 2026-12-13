package helpers

import (
	"strings"

	"golang.org/x/net/html"
)

// ImageSourcesFromHTML returns the src value of every <img> element in the
// given HTML, in document order. It tolerates malformed markup and ignores
// images without a usable src.
func ImageSourcesFromHTML(source string) []string {
	var sources []string
	tokenizer := html.NewTokenizer(strings.NewReader(source))

	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return sources
		case html.StartTagToken, html.SelfClosingTagToken:
			token := tokenizer.Token()
			if !strings.EqualFold(token.Data, "img") {
				continue
			}
			for _, attr := range token.Attr {
				if !strings.EqualFold(attr.Key, "src") {
					continue
				}
				if src := strings.TrimSpace(attr.Val); src != "" {
					sources = append(sources, src)
				}
				break
			}
		}
	}
}

// ReplaceImageSources rewrites the src attribute of every <img> whose current
// value is a key in replacements. All other markup is preserved verbatim.
func ReplaceImageSources(source string, replacements map[string]string) string {
	if len(replacements) == 0 {
		return source
	}

	var builder strings.Builder
	builder.Grow(len(source))

	tokenizer := html.NewTokenizer(strings.NewReader(source))
	for {
		tokenType := tokenizer.Next()
		if tokenType == html.ErrorToken {
			return builder.String()
		}

		if tokenType == html.StartTagToken || tokenType == html.SelfClosingTagToken {
			token := tokenizer.Token()
			raw := tokenizer.Raw()
			if strings.EqualFold(token.Data, "img") && replaceImageSource(&token, replacements) {
				builder.WriteString(token.String())
				continue
			}
			builder.Write(raw)
			continue
		}

		builder.Write(tokenizer.Raw())
	}
}

func replaceImageSource(token *html.Token, replacements map[string]string) bool {
	changed := false
	for i := range token.Attr {
		if !strings.EqualFold(token.Attr[i].Key, "src") {
			continue
		}
		if replacement, ok := replacements[strings.TrimSpace(token.Attr[i].Val)]; ok {
			token.Attr[i].Val = replacement
			changed = true
		}
	}
	return changed
}
