package prose

import (
	"iter"
	"regexp"
	"strings"
)

var (
	codeSpan = regexp.MustCompile("`[^`]+`")
	listMark = regexp.MustCompile(`^\s*([-*+]|\d+[.)])\s`)

	// markup matches the "- " of a list item, the "> " of a quote, the "](guide.md)" of a link, and each * or _.
	markup = regexp.MustCompile(`^\s*([-*+]|\d+[.)]|>)\s+|\]\([^)]*\)|[*_]`)
)

type lineKind int

const (
	skipped   lineKind = iota // ## Refunds
	paragraph                 // A refund takes two days.
	listItem                  // - A refund takes two days.
)

type markdown struct {
	fence Fence

	inFrontMatter, inComment, inList bool

	afterBlank   bool
	indentIsCode bool // false right below a paragraph, whose next line may be indented
}

func (m *markdown) kind(i int, line string) lineKind {
	trimmed := strings.TrimSpace(line)
	indented := strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t")
	afterBlank := m.afterBlank
	m.afterBlank = trimmed == ""
	switch {
	case i == 0 && trimmed == "---":
		m.inFrontMatter = true
	case m.inFrontMatter:
		m.inFrontMatter = trimmed != "---"
	case m.fence.Holds(line):
	case m.inComment, strings.HasPrefix(trimmed, "<!--"):
		m.inComment = !strings.Contains(trimmed, "-->")
	case trimmed == "":
		// In a list, an indented line after a blank one is a paragraph of the item.
		m.indentIsCode = m.indentIsCode || !m.inList
	case indented && m.indentIsCode:
	case strings.HasPrefix(trimmed, "#"):
		m.indentIsCode, m.inList = false, false
	case listMark.MatchString(line):
		m.indentIsCode, m.inList = false, true
		return listItem
	default:
		m.indentIsCode, m.inList = false, m.inList && (indented || !afterBlank)
		return paragraph
	}

	return skipped
}

func markdownText(src string) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		var m markdown
		for i, line := range strings.Split(src, "\n") {
			text := codeSpan.ReplaceAllString(line, "code")
			text = strings.TrimSpace(markup.ReplaceAllString(text, ""))
			kind, isTableRow := m.kind(i, line), strings.HasPrefix(text, "|")
			if kind == skipped || isTableRow {
				text = ""
			}

			// The item before this one may end without a period.
			if kind == listItem && !yield(i+1, "") {
				return
			}

			if !yield(i+1, text) {
				return
			}
		}
	}
}
