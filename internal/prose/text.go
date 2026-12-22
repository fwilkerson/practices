package prose

import (
	"iter"
	"regexp"
	"strings"
)

// clauseEnd matches the end of a clause within a line of a capture.
var clauseEnd = regexp.MustCompile(`[:;] `)

// marks matches what plain leaves out of a line of Markdown: a list mark, a quote mark, a link's target and each
// emphasis mark.
var marks = regexp.MustCompile(`^\s*([-*+]|\d+[.)]|>)\s+|\]\([^)]*\)|[*_]`)

// codeSpan matches a code span, which plain counts as one word.
var codeSpan = regexp.MustCompile("`[^`]+`")

// textLine is a line that Text yields. An empty text ends a sentence.
type textLine struct {
	line int
	text string
}

// Captures returns the path of each capture under root.
func Captures(root string) ([]string, error) {
	var captures []string
	err := walk(root, func(path string) error {
		if isCapture(path) {
			captures = append(captures, path)
		}

		return nil
	})

	return captures, err
}

// Text yields each line of text in the Markdown file or the capture at path, which holds src, with the line's number.
// It yields an empty line between two paragraphs or list items, so no sentence runs from one into the
// next. A line of a Markdown
// file comes as plain words. A code span is one word. A list mark, a quote mark, an emphasis mark and a link's target
// are left out. A row of a table is no text. A line of a capture comes as its clauses, each followed by an empty line,
// as captureText splits them.
func Text(path string, src []byte) iter.Seq2[int, string] {
	lines := markdownText(string(src))
	if isCapture(path) {
		lines = captureText(string(src))
	}

	return func(yield func(int, string) bool) {
		for _, l := range lines {
			if !yield(l.line, l.text) {
				return
			}
		}
	}
}

// captureText returns each clause of each line of a state in src, a capture, with an empty line after it. A clause
// ends where its line does, or at a colon or a semicolon that a space follows. So each part of a message that chains
// them, as a Go error does, is counted alone.
func captureText(src string) []textLine {
	var lines []textLine
	for _, l := range captureLines(src) {
		for _, clause := range clauseEnd.Split(l.text, -1) {
			lines = append(lines, textLine{l.line, clause}, textLine{l.line, ""})
		}
	}

	return lines
}

// markdownText returns each line of a paragraph or a list item in src, a Markdown file, as plain words. An empty
// line stands for each other line, and comes before the first line of a list item.
func markdownText(src string) []textLine {
	var (
		lines []textLine
		m     markdown
	)
	for i, line := range strings.Split(src, "\n") {
		kind, text := m.kind(i, line), plain(line)
		switch {
		case kind == skipped, strings.HasPrefix(text, "|"):
			lines = append(lines, textLine{i + 1, ""})
		case kind == item:
			lines = append(lines, textLine{i + 1, ""}, textLine{i + 1, text})
		default:
			lines = append(lines, textLine{i + 1, text})
		}
	}

	return lines
}

// plain returns line, a line of Markdown, with its marks left out, and each code span as the one word "code".
func plain(line string) string {
	return strings.TrimSpace(marks.ReplaceAllString(codeSpan.ReplaceAllString(line, "code"), ""))
}
