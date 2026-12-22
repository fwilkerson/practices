package prose

import (
	"iter"
	"regexp"
	"strings"
)

var (
	// codeOrComment matches `go run .` and <!-- a note -->, each with the text up to the next space, such as a period.
	// It also matches backticks with no partner, so that none of them pairs with the backtick of a later code span.
	codeOrComment = regexp.MustCompile("(?s)(```.+?```|``.+?``|`[^`]+`|<!--.*?-->)([^\\s`<]*)|`+")

	listMark  = regexp.MustCompile(`^\s*([-*+]|\d+[.)])\s`)
	quoteMark = regexp.MustCompile(`^(\s*)(>\s?)+`)

	// linkOrEmphasis matches the "](guide.md)" of a link, and each * or _.
	linkOrEmphasis = regexp.MustCompile(`\]\([^)]*\)|[*_]`)
)

type lineKind int

const (
	skipped   lineKind = iota // ## Refunds
	paragraph                 // A refund takes two days.
	listItem                  // - A refund takes two days.
)

type markdown struct {
	fence         Fence
	fenceIsQuoted bool

	inFrontMatter, inComment, inList bool

	afterBlank   bool
	indentIsCode bool // false right below a paragraph, whose next line may be indented
}

func (m *markdown) inCodeBlock(line string) bool {
	unquoted := unquote(line)
	isQuoted := unquoted != line
	if m.fenceIsQuoted && !isQuoted {
		m.fence = Fence{} // The end of a quote also ends its code block.
	}

	if m.fence.opening == "" {
		m.fenceIsQuoted = isQuoted
	}

	// A block outside a quote may hold the line "> ```", which does not close the block.
	if m.fenceIsQuoted {
		line = unquoted
	}

	return m.fence.Holds(line)
}

func (m *markdown) kind(i int, line string) lineKind {
	unquoted := unquote(line)
	trimmed := strings.TrimSpace(unquoted)
	indented := strings.HasPrefix(unquoted, "    ") || strings.HasPrefix(unquoted, "\t")
	afterBlank := m.afterBlank
	m.afterBlank = trimmed == ""
	switch {
	case i == 0 && trimmed == "---":
		m.inFrontMatter = true
	case m.inFrontMatter:
		m.inFrontMatter = trimmed != "---"
	case m.inCodeBlock(line):
	case m.inComment, strings.HasPrefix(trimmed, "<!--"):
		m.inComment = !strings.Contains(trimmed, "-->")
	case trimmed == "":
		// In a list, an indented line after a blank one is a paragraph of the item.
		m.indentIsCode = m.indentIsCode || !m.inList
	case indented && m.indentIsCode:
	case strings.HasPrefix(trimmed, "#"):
		m.indentIsCode, m.inList = false, false
	case listMark.MatchString(unquoted):
		m.indentIsCode, m.inList = false, true
		return listItem
	default:
		m.indentIsCode, m.inList = false, m.inList && (indented || !afterBlank)
		return paragraph
	}

	return skipped
}

func markdownText(src string) iter.Seq2[int, string] {
	var (
		m       markdown
		numbers []int
		texts   []string
	)
	for i, line := range strings.Split(src, "\n") {
		kind := m.kind(i, line)
		text := strings.TrimSpace(listMark.ReplaceAllString(unquote(line), ""))
		if isTableRow := strings.HasPrefix(text, "|"); kind == skipped || isTableRow {
			text = ""
		}

		// The item before this one may end without a period.
		if kind == listItem {
			numbers, texts = append(numbers, i+1), append(texts, "")
		}

		numbers, texts = append(numbers, i+1), append(texts, text)
	}

	return func(yield func(int, string) bool) {
		for i, text := range replaceCodeAndComments(texts) {
			// An empty line would end the sentence that goes on after a comment.
			if onlyComment := strings.TrimSpace(text) == "" && texts[i] != ""; onlyComment {
				continue
			}

			if !yield(numbers[i], strings.TrimSpace(linkOrEmphasis.ReplaceAllString(text, ""))) {
				return
			}
		}
	}
}

// replaceCodeAndComments takes all lines at once, since a code span or a comment may end on a later line. Neither goes
// past an empty line, which ends its paragraph.
func replaceCodeAndComments(lines []string) []string {
	paragraphs := strings.Split(strings.Join(lines, "\n"), "\n\n")
	for i, p := range paragraphs {
		paragraphs[i] = codeOrComment.ReplaceAllStringFunc(p, func(match string) string {
			m := codeOrComment.FindStringSubmatch(match)
			mark, afterMark := m[1], m[2]
			if mark == "" {
				return match
			}

			word := "code"
			if strings.HasPrefix(mark, "<!--") {
				word = ""
			}

			// The line ends go last, so that the period after a code span stays in the span's word.
			return word + afterMark + strings.Repeat("\n", strings.Count(match, "\n"))
		})
	}

	return strings.Split(strings.Join(paragraphs, "\n\n"), "\n")
}

func unquote(line string) string { return quoteMark.ReplaceAllString(line, "$1") }
