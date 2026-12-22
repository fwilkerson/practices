package prose

import (
	"regexp"
	"strings"
)

// listItem matches the line that starts an item of a Markdown list.
var listItem = regexp.MustCompile(`^\s*([-*+]|\d+[.)])\s`)

// lineKind is what a line of a Markdown file is to markdownText.
type lineKind int

const (
	skipped lineKind = iota // a line that is no text, which ends the sentence before it
	prose                   // a line of a paragraph, or the next line of a list item
	item                    // the first line of a list item
)

// markdown is the state of a Markdown file read line by line. Each bool says whether the line before is in a block
// of its kind, or is blank. code also holds after a blank line outside a list, where an indented line starts a code
// block.
type markdown struct {
	fence Fence

	front, comment, code, list, blank bool
}

// kind reads line, the line of index i, and returns what it is.
func (m *markdown) kind(i int, line string) lineKind {
	trimmed := strings.TrimSpace(line)
	blank, indented := m.blank, strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t")
	m.blank = trimmed == ""
	switch {
	case i == 0 && trimmed == "---", m.front && trimmed == "---":
		m.front = i == 0
	case m.front:
	case m.fence.Holds(line):
	case m.comment, strings.HasPrefix(trimmed, "<!--"):
		m.comment = !strings.Contains(trimmed, "-->")
	case m.blank:
		m.code = m.code || !m.list
	case indented && m.code:
	case strings.HasPrefix(trimmed, "#"):
		m.code, m.list = false, false
	case listItem.MatchString(line):
		m.code, m.list = false, true
		return item
	default:
		m.code, m.list = false, m.list && (indented || !blank)
		return prose
	}

	return skipped
}
