// Package markup reads the HTML pages and texts of cinema programmes.
package markup

import (
	"bytes"
	"fmt"
	stdhtml "html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

func Parse(body []byte) (*html.Node, error) {
	root, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("invalid page")
	}
	return root, nil
}

func Attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func HasClass(n *html.Node, class string) bool {
	return slices.Contains(strings.Fields(Attr(n, "class")), class)
}

func Classed(class string) func(*html.Node) bool {
	return func(n *html.Node) bool { return HasClass(n, class) }
}

func Tagged(tag string) func(*html.Node) bool {
	return func(n *html.Node) bool { return n.Data == tag }
}

// Text is the cleaned text below n, empty for no node.
func Text(n *html.Node) string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	for c := range n.Descendants() {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return Clean(b.String())
}

// All lists the elements below n that match.
func All(n *html.Node, match func(*html.Node) bool) []*html.Node {
	var found []*html.Node
	for c := range n.Descendants() {
		if c.Type == html.ElementNode && match(c) {
			found = append(found, c)
		}
	}
	return found
}

// First is the first element below n that matches, nil without any.
func First(n *html.Node, match func(*html.Node) bool) *html.Node {
	if n == nil {
		return nil
	}
	for c := range n.Descendants() {
		if c.Type == html.ElementNode && match(c) {
			return c
		}
	}
	return nil
}

func Clean(value string) string {
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return ' '
		}
		return r
	}, stdhtml.UnescapeString(value))
	return strings.Join(strings.Fields(value), " ")
}

var duration = regexp.MustCompile(`^([0-9]{1,2})h([0-9]{2})$`)

// Minutes reads a runtime written 1h42, 0 when it is something else.
func Minutes(value string) int {
	m := duration.FindStringSubmatch(value)
	if m == nil {
		return 0
	}
	h, _ := strconv.Atoi(m[1])
	rest, _ := strconv.Atoi(m[2])
	return h*60 + rest
}
