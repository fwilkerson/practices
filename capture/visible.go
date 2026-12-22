package capture

import (
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

var blocks = strings.Fields(`address article aside blockquote body br caption dd details dialog div dl dt fieldset
	figcaption figure footer form h1 h2 h3 h4 h5 h6 header hr html legend li main nav ol option p pre section
	summary table tbody td tfoot th thead title tr ul`)

// \pZ also matches the non-breaking space of "Fish&nbsp;&amp; chips".
var spaces = regexp.MustCompile(`[\s\v\x{85}\pZ]+`)

type viewer struct {
	lines []string
	line  string
}

func (v *viewer) addText(s string, inPre bool) {
	if !inPre {
		s = spaces.ReplaceAllString(s, " ")
		if v.line == "" || strings.HasSuffix(v.line, " ") {
			s = strings.TrimPrefix(s, " ")
		}
	}

	for i, line := range strings.Split(s, "\n") {
		if i > 0 {
			v.endLine()
		}

		v.line += line
	}
}

func (v *viewer) endLine() {
	if strings.TrimSpace(v.line) != "" {
		v.lines = append(v.lines, strings.TrimRight(v.line, " \t\r"))
	}

	v.line = ""
}

func (v *viewer) read(n *html.Node, inPre bool) {
	if n.Type == html.TextNode {
		v.addText(n.Data, inPre)
		return
	}

	if unseen(n) {
		return
	}

	v.separate(n)
	v.addText(fieldText(n), false)
	for child := range n.ChildNodes() {
		v.read(child, inPre || n.Data == "pre" || n.Data == "textarea")
	}

	v.separate(n)
}

// separate keeps the text of n apart from the text beside it, as in "<p>Soup<button>Add</button></p>".
func (v *viewer) separate(n *html.Node) {
	switch {
	case slices.Contains(blocks, n.Data):
		v.endLine()
	case slices.Contains([]string{"button", "input", "textarea"}, n.Data):
		v.addText(" ", false)
	}
}

func attribute(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}

	return ""
}

// fieldText returns the text that a browser draws in a form field from its attributes: the value, or the placeholder.
func fieldText(n *html.Node) string {
	switch n.Data {
	case "input":
		noText := []string{"checkbox", "color", "file", "image", "password", "radio", "range"}
		drawn := !slices.Contains(noText, strings.ToLower(attribute(n, "type")))
		if value := attribute(n, "value"); drawn && value != "" {
			return value
		}
	case "textarea":
		if n.FirstChild != nil {
			return ""
		}
	}

	return attribute(n, "placeholder")
}

func unseen(n *html.Node) bool {
	if n.Data == "input" && strings.EqualFold(attribute(n, "type"), "hidden") {
		return true
	}

	return slices.Contains([]string{"script", "style", "template", "noscript"}, n.Data) ||
		slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == "hidden" })
}

func visible(page string) (string, error) {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return "", err
	}

	var v viewer
	v.read(doc, false)
	v.endLine()
	return strings.Join(v.lines, "\n") + "\n", nil
}
