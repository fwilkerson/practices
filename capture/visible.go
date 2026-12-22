package capture

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
)

var blocks = strings.Fields(`address article aside blockquote body br caption dd details dialog div dl dt fieldset
	figcaption figure footer form h1 h2 h3 h4 h5 h6 header hr html legend li main nav ol option p pre section
	summary table tbody td tfoot th thead title tr ul`)

func visible(page string) (string, error) {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return "", err
	}

	var v viewer
	v.read(doc, false)
	v.endLine(false)
	return strings.Join(v.lines, "\n") + "\n", nil
}

type viewer struct {
	lines []string
	line  strings.Builder
}

func (v *viewer) read(n *html.Node, inPre bool) {
	switch {
	case n.Type == html.TextNode:
		v.addText(n.Data, inPre)
		return
	case unseen(n):
		return
	}

	isBlock := slices.Contains(blocks, n.Data)
	if isBlock {
		v.endLine(inPre)
	}

	inPre = inPre || n.Data == "pre"
	if label := inputLabel(n); label != "" {
		v.addText(" "+label+" ", inPre)
	}

	for child := range n.ChildNodes() {
		v.read(child, inPre)
	}

	if isBlock {
		v.endLine(inPre)
	}
}

func unseen(n *html.Node) bool {
	if n.Data == "input" && attribute(n, "type") == "hidden" {
		return true
	}

	return slices.Contains([]string{"script", "style", "template", "noscript"}, n.Data) ||
		slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == "hidden" })
}

// inputLabel returns the text a browser draws inside a form control: a button's value, or a placeholder.
func inputLabel(n *html.Node) string {
	if n.Data == "input" && slices.Contains([]string{"submit", "button", "reset"}, attribute(n, "type")) {
		return attribute(n, "value")
	}

	return attribute(n, "placeholder")
}

func attribute(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}

	return ""
}

func (v *viewer) addText(s string, inPre bool) {
	if !inPre {
		v.line.WriteString(s)
		return
	}

	for i, line := range strings.Split(s, "\n") {
		if i > 0 {
			v.endLine(inPre)
		}

		v.line.WriteString(line)
	}
}

func (v *viewer) endLine(inPre bool) {
	line := strings.TrimRight(v.line.String(), " \t\r")
	if !inPre {
		line = strings.Join(strings.Fields(line), " ")
	}

	if strings.TrimSpace(line) != "" {
		v.lines = append(v.lines, line)
	}

	v.line.Reset()
}
