package prose

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strings"

	"github.com/fwilkerson/practices/internal/smell"
	"github.com/fwilkerson/practices/internal/style"
)

// exampleOutput matches the comment of an Example that holds its output, which go test checks.
var exampleOutput = regexp.MustCompile(`(?i)^(unordered )?output:`)

// goPieces returns a piece for each comment of the Go file at path, which holds src. A package's doc is a doc piece.
// A comment that holds only directives, such as //go:embed, is no piece. Neither is the output of an Example. A
// generated file has none.
func goPieces(path string, src []byte, tests map[Reader]string) ([]Piece, error) {
	if style.Generated(src) {
		return nil, nil
	}

	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}

	about := map[*ast.CommentGroup][]ast.Node{}
	for n, groups := range ast.NewCommentMap(fset, f, f.Comments) {
		for _, g := range groups {
			about[g] = append(about[g], n)
		}
	}

	var pieces []Piece
	for _, g := range f.Comments {
		if text := strings.TrimSpace(g.Text()); text == "" || exampleOutput.MatchString(text) {
			continue
		}

		p := Piece{Reader: doc, Path: path, Line: fset.PositionFor(g.Pos(), false).Line, Smells: smells(g.Text())}
		p.Key = key(doc, tests, g.Text(), "")
		if g != f.Doc {
			p.Reader, p.Key = comment, key(comment, tests, g.Text(), codeOf(fset, f, src, about[g]))
		}

		pieces = append(pieces, p)
	}

	return pieces, nil
}

// codeOf returns the source of nodes, in the order of the file, with every comment inside them left out. A node that
// is the file itself adds nothing, so a comment that CommentMap gives to no declaration is about no code.
func codeOf(fset *token.FileSet, f *ast.File, src []byte, nodes []ast.Node) string {
	slices.SortFunc(nodes, func(a, b ast.Node) int { return int(a.Pos() - b.Pos()) })
	tf := fset.File(f.Pos())
	var code strings.Builder
	for _, n := range nodes {
		if n == f {
			continue
		}

		at := tf.Offset(n.Pos())
		for _, g := range f.Comments {
			for _, c := range g.List {
				if c.Pos() >= n.Pos() && c.End() <= n.End() {
					code.Write(src[at:tf.Offset(c.Pos())])
					at = tf.Offset(c.End())
				}
			}
		}

		code.Write(src[at:tf.Offset(n.End())])
		code.WriteString("\n")
	}

	return code.String()
}

// listItem matches the line that starts an item of a Markdown list.
var listItem = regexp.MustCompile(`^\s*([-*+]|\d+[.)])\s`)

// markdownPieces returns a piece for each paragraph or list item of the Markdown file at path, which holds src. It
// skips a fenced code block, an indented code block, a heading, an HTML comment and a YAML front matter.
func markdownPieces(path string, src []byte, tests map[Reader]string) ([]Piece, error) {
	var (
		pieces []Piece
		text   []string
		start  int
	)
	end := func() {
		if len(text) > 0 {
			joined := strings.Join(text, "\n")
			pieces = append(pieces, Piece{Reader: doc, Path: path, Line: start, Key: key(doc, tests, joined, ""),
				Smells: smells(joined)})
		}

		text = nil
	}

	var m markdown
	for i, line := range strings.Split(string(src), "\n") {
		switch m.kind(i, line) {
		case prose:
			if len(text) == 0 {
				start = i + 1
			}

			text = append(text, line)
		case item:
			end()
			start, text = i+1, []string{line}
		default:
			end()
		}
	}

	end()
	return pieces, nil
}

// lineKind is what a line of a Markdown file is to markdownPieces.
type lineKind int

const (
	skipped lineKind = iota // a line of no piece, which ends the piece before it
	prose                   // a line of a paragraph, or the next line of a list item
	item                    // the first line of a list item
)

// markdown is the state of a Markdown file read line by line. Each field says whether the line before is in a block
// of its kind, or is blank. code also holds after a blank line outside a list, where an indented line starts a code
// block.
type markdown struct {
	front, fence, comment, code, list, blank bool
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
	case strings.HasPrefix(trimmed, "```"), strings.HasPrefix(trimmed, "~~~"):
		m.fence = !m.fence
	case m.fence:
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

// capturePieces returns a piece for each line of a state in the capture at path, which holds src. A blank line is
// no piece, and neither is the capture's first line or the line that names a state.
func capturePieces(path string, src []byte, tests map[Reader]string) ([]Piece, error) {
	var pieces []Piece
	for _, l := range captureLines(string(src)) {
		pieces = append(pieces, Piece{Reader: shown, Path: path, Line: l.line, Key: key(shown, tests, l.text, ""),
			Smells: smells(l.text)})
	}

	return pieces, nil
}

// smells returns the smells of text, with commas between.
func smells(text string) string { return strings.Join(smell.Of(text), ", ") }
