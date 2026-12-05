package config

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/microcosm-cc/bluemonday"
	"golang.org/x/net/html"
)

// CSSOverrideMaxBytes bounds the stored stylesheet so a hand-edited config
// cannot grow the WebSocket payload without limit.
const CSSOverrideMaxBytes = 64 << 10

// cssOverridePolicy keeps the raw text of a <style> element so ordinary CSS is
// not HTML-escaped, while every other element and attribute is still removed.
// The sanitizer only accepts the result when it is exactly one attribute-free
// <style> element; anything that managed to close the element and inject
// markup is dropped as a whole.
var cssOverridePolicy = func() *bluemonday.Policy {
	policy := bluemonday.NewPolicy()
	policy.AllowUnsafe(true)
	policy.AllowElements("style")
	return policy
}()

// cssLegacyPatterns removes CSS that can still trigger script execution or load
// external stylesheets in older engines. The overlay injects the value as plain
// text, so these are a second line of defence rather than the XSS boundary.
var cssLegacyPatterns = regexp.MustCompile(`(?i)@import\b|expression\s*\(|(?:javascript|vbscript)\s*:|-moz-binding\s*:|behavior\s*:|<!--|-->`)

// cssMarkupPattern catches tag-like text that survived inside the raw style
// element, for example CSS that embeds "<style>" or a closing tag. Such content
// is never needed in a stylesheet, and refusing it keeps the stored value free
// of anything an HTML parser could later pick up.
var cssMarkupPattern = regexp.MustCompile(`(?i)<\s*/?\s*(?:[a-z][a-z0-9-]*|!)`)

// SanitizeCSSOverride returns a stylesheet that is safe to hand to the overlay.
// Empty input means "override disabled". Content that cannot be reduced to a
// single style element is dropped instead of being repaired.
func SanitizeCSSOverride(raw string) string {
	css := normalizeCSSNewlines(raw)
	if css == "" {
		return ""
	}
	if len(css) > CSSOverrideMaxBytes {
		css = truncateUTF8(css, CSSOverrideMaxBytes)
	}
	sanitized := cssOverridePolicy.Sanitize("<style>" + css + "</style>")
	text, ok := singleStyleElementText(sanitized)
	if !ok || cssMarkupPattern.MatchString(text) {
		return ""
	}
	text = cssLegacyPatterns.ReplaceAllString(text, "")
	return strings.TrimSpace(text)
}

// singleStyleElementText extracts the CSS text when the document contains
// nothing but one <style> element and whitespace.
func singleStyleElementText(markup string) (string, bool) {
	doc, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		return "", false
	}
	var style *html.Node
	ok := true
	var walk func(node *html.Node, insideStyle bool)
	walk = func(node *html.Node, insideStyle bool) {
		if !ok {
			return
		}
		switch node.Type {
		case html.ElementNode:
			switch node.Data {
			case "html", "head", "body":
			case "style":
				if insideStyle || style != nil || len(node.Attr) != 0 {
					ok = false
					return
				}
				style = node
				insideStyle = true
			default:
				ok = false
				return
			}
		case html.TextNode:
			if !insideStyle && strings.TrimSpace(node.Data) != "" {
				ok = false
				return
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child, insideStyle)
		}
	}
	walk(doc, false)
	if !ok || style == nil {
		return "", false
	}
	var builder strings.Builder
	for child := style.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.TextNode {
			return "", false
		}
		builder.WriteString(child.Data)
	}
	return builder.String(), true
}

func normalizeCSSNewlines(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	return strings.TrimSpace(value)
}

func truncateUTF8(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	value = value[:limit]
	for len(value) > 0 && !utf8.ValidString(value) {
		value = value[:len(value)-1]
	}
	return value
}
