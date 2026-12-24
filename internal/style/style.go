// Package style finds style problems that gofmt ignores, such as a line over 120 columns or a comment sentence over 25
// words. The doc of cmd/style lists every rule. This prints the problems in each file under the working directory:
//
//	err := style.Walk(".", func(path string, src []byte) error {
//		_, problems, err := style.Check(path, src)
//		for _, p := range problems {
//			fmt.Printf("%s:%d: %s\n", path, p.Line, p.Msg)
//		}
//
//		return err
//	})
//
// A line of its output:
//
//	order.go:16: the line is wider than 120 columns
//
// [Walk] skips generated files, because the generator would overwrite any fix. If you find a file another way, skip the
// file when [Generated] returns true, since [Check] fixes a generated file like any other.
package style

import (
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"iter"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	maxColumns = 120
	tabColumns = 4
	maxWords   = 25
)

const (
	needsBlank    = "the line breaks this rule: a blank line follows a closing brace"
	extraBlank    = "the line breaks this rule: an if sits directly under the statement it checks"
	tooWide       = "the line is wider than 120 columns"
	longInComment = "a sentence in this comment has more than 25 words. Reword it, and split it only between ideas."
	notGofmt      = "the file is not formatted as gofmt formats it"
)

// Messages to pass to [LongSentences], for a Markdown file and for a capture.
const (
	LongInMarkdown = "a sentence that starts here has more than 25 words. Reword it, and split it only between ideas."
	LongInCapture  = "the program shows a sentence of more than 25 words here. Reword it in the code that prints it, " +
		"then run the test that writes this capture."
)

var (
	exampleOutput = regexp.MustCompile(`(?i)^// (unordered )?output:`)

	// proseLine matches a line of a comment, but not a directive such as //go:embed. Nor does it match an indented
	// line, such as code or a list item that gofmt indented.
	proseLine = regexp.MustCompile(`^// ([^ \t]|$)`)

	sentenceEnd = regexp.MustCompile(`[.?!]["')]*$`) // Matches the end of "done." and of "(done.)".
)

// Problem is a place where a file breaks a rule. Fixed is true if [Check] fixed it in the source it returned.
type Problem struct {
	Line  int
	Msg   string
	Fixed bool
}

type file struct {
	*ast.File
	fset  *token.FileSet
	path  string
	lines []string // Each line ends in its "\n".
}

func (f *file) adjacentStatements() iter.Seq2[ast.Stmt, ast.Stmt] {
	return func(yield func(prev, next ast.Stmt) bool) {
		for n := range ast.Preorder(f.File) {
			list := statements(n)
			for i := 1; i < len(list); i++ {
				if !yield(list[i-1], list[i]) {
					return
				}
			}
		}
	}
}

func (f *file) closesBlock(s ast.Stmt) bool {
	end := f.line(s.End())
	for n := range ast.Preorder(s) {
		block, ok := n.(*ast.BlockStmt)
		if !ok || f.line(block.Rbrace) != end {
			continue
		}

		// In "}, func() {})", the first brace may close a composite literal, which needs no blank line after it.
		column := f.fset.PositionFor(block.Rbrace, false).Column
		if strings.TrimSpace(f.lines[end-1][:column-1]) == "" {
			return true
		}
	}

	return false
}

func (f *file) commentLines() map[int]bool {
	in := map[int]bool{}
	for _, group := range f.Comments {
		for _, c := range group.List {
			for n := f.line(c.Pos()); n <= f.line(c.End()); n++ {
				in[n] = true
			}
		}
	}

	return in
}

// commentText yields the lines of each comment in the form that LongSentences reads.
func (f *file) commentText() iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		for _, group := range f.Comments {
			if exampleOutput.MatchString(group.List[0].Text) {
				continue
			}

			for _, c := range group.List {
				if !yield(f.line(c.Pos()), proseOf(c)) {
					return
				}
			}

			if !yield(f.line(group.End()), "") {
				return
			}
		}
	}
}

func (f *file) fixBlankLines() (string, []Problem) {
	var problems []Problem
	fixed := slices.Clone(f.lines)
	inComment := f.commentLines()
	for prev, next := range f.adjacentStatements() {
		end, start := f.line(prev.End()), f.line(next.Pos())
		var blanks []int
		for n := end + 1; n < start; n++ {
			if strings.TrimSpace(f.lines[n-1]) == "" && !inComment[n] {
				blanks = append(blanks, n)
			}
		}

		switch {
		case checks(next, prev):
			for _, n := range blanks {
				fixed[n-1] = ""
			}

			if len(blanks) > 0 {
				problems = append(problems, Problem{Line: start, Msg: extraBlank, Fixed: true})
			}
		case len(blanks) == 0 && f.closesBlock(prev):
			fixed[end-1] += "\n"
			problems = append(problems, Problem{Line: start, Msg: needsBlank, Fixed: true})
		}
	}

	return strings.Join(fixed, ""), problems
}

// PositionFor ignores //line directives, which would give a line that is not in the file.
func (f *file) line(p token.Pos) int { return f.fset.PositionFor(p, false).Line }

func (f *file) tableRows() map[int]bool {
	rows := map[int]bool{}
	for n := range ast.Preorder(f.File) {
		if table, ok := n.(*ast.CompositeLit); ok && f.line(table.Lbrace) != f.line(table.Rbrace) {
			for _, row := range table.Elts {
				rows[f.line(row.Pos())] = true
			}
		}
	}

	return rows
}

func (f *file) wideLines() []Problem {
	var problems []Problem
	rows := f.tableRows()
	for i, l := range f.lines {
		l = strings.TrimSuffix(l, "\n")
		columns := utf8.RuneCountInString(l) + (tabColumns-1)*strings.Count(l, "\t")
		if columns > maxColumns && !rows[i+1] {
			problems = append(problems, Problem{Line: i + 1, Msg: tooWide})
		}
	}

	return problems
}

// Check returns src with its blank lines, formatting and order fixed, and every problem it found, fixed or not.
// Each Problem's Line counts lines in src, not in the fixed source. Check reads no file at path. If path
// ends in _test.go, Check puts the functions that go test runs above the others. A parse error names path.
func Check(path string, src []byte) ([]byte, []Problem, error) {
	f, err := parse(path, src)
	if err != nil {
		return nil, nil, err
	}

	formatted, err := format.Source(src)
	if err != nil {
		return nil, nil, err
	}

	_, problems := f.fixBlankLines()
	problems = append(problems, f.wideLines()...)
	problems = append(problems, LongSentences(f.commentText(), longInComment)...)
	if string(formatted) != string(src) {
		problems = append(problems, Problem{Line: 1, Msg: notGofmt, Fixed: true})
	}

	problems = append(problems, f.orderProblems()...)
	slices.SortStableFunc(problems, func(p, q Problem) int { return p.Line - q.Line })

	// gofmt splits "if ok { f() }" over three lines, and only then can a blank line go under its brace.
	spaced, err := spaceStatements(path, formatted)
	if err != nil {
		return nil, nil, err
	}

	ordered, err := sortDeclarations(path, spaced)
	return ordered, problems, err
}

// Files returns the path of each file in dir that matches pattern, such as *_test.go, unless [Skips] reports its name.
// An editor can leave a file such as .#order_test.go there, which go test ignores and which may not parse.
func Files(dir, pattern string) []string {
	files, _ := filepath.Glob(filepath.Join(dir, pattern))
	return slices.DeleteFunc(files, func(path string) bool { return Skips(filepath.Base(path)) })
}

// Generated reports whether src has the line that marks generated code, above its package clause:
//
//	// Code generated by sqlc. DO NOT EDIT.
//
// https://go.dev/s/generatedcode defines that line. If the package clause does not parse, Generated
// returns false, and [Check] then returns the parse error.
func Generated(src []byte) bool {
	f, err := parser.ParseFile(token.NewFileSet(), "", src, parser.PackageClauseOnly|parser.ParseComments)
	return err == nil && ast.IsGenerated(f)
}

// LongSentences returns a [Problem] with the message msg for each sentence of more than 25 words. For a Markdown file
// or a capture, Text of package internal/prose makes the text from the file's path and content:
//
//	problems := style.LongSentences(prose.Text("README.md", src), style.LongInMarkdown)
//
// To check text of another kind, write an iterator that yields each line with its line number. A sentence ends at a
// ".", "?", "!" or an empty line, so it can span lines. Yield an empty line in place of a heading or a line of code, or
// the sentences around it count as one.
func LongSentences(text iter.Seq2[int, string], msg string) []Problem {
	var problems []Problem
	start, words := 0, 0
	endSentence := func() {
		if words > maxWords {
			problems = append(problems, Problem{Line: start, Msg: msg})
		}

		words = 0
	}

	for n, line := range text {
		if line == "" {
			endSentence()
		}

		for word := range strings.FieldsSeq(line) {
			if words == 0 {
				start = n
			}

			words++
			if sentenceEnd.MatchString(word) {
				endSentence()
			}
		}
	}

	endSentence()
	return problems
}

// Skips reports whether name is testdata, vendor, or starts with . or _. A command that reads Go files skips a file or
// directory so named, as go test ./... does. name is the last part of a path, such as order.go. Skips(".") is true, so
// do not ask it about the directory a walk starts from.
func Skips(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata" || name == "vendor"
}

// Walk calls visit for each Go file under root, except generated files. Each path starts with root. Walk skips each
// file and directory under root whose name [Skips] reports. Walk stops at the first error that visit returns, and
// returns that error.
func Walk(root string, visit func(path string, src []byte) error) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case path != root && Skips(d.Name()): // The usual root is ".", which Skips would take for a hidden directory.
			if d.IsDir() {
				return filepath.SkipDir
			}

			return nil
		case d.IsDir() || !strings.HasSuffix(path, ".go"):
			return nil
		}

		src, err := os.ReadFile(path)
		if err != nil || Generated(src) {
			return err
		}

		return visit(path, src)
	})
}

func assignedNames(s ast.Stmt) []string {
	assign, ok := s.(*ast.AssignStmt)
	if !ok {
		return nil
	}

	var names []string
	for _, e := range assign.Lhs {
		if id, ok := e.(*ast.Ident); ok && id.Name != "_" {
			names = append(names, id.Name)
		}
	}

	return names
}

// checks reports whether next is an if whose condition uses a name that prev assigns, as in err := f(); if err != nil.
func checks(next, prev ast.Stmt) bool {
	check, ok := next.(*ast.IfStmt)
	if !ok || check.Init != nil {
		return false
	}

	assigned := assignedNames(prev)
	// A field can share a variable's name: after name := f(), the name in user.name is not that variable.
	fields := map[*ast.Ident]bool{}
	for n := range ast.Preorder(check.Cond) {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			fields[n.Sel] = true
		case *ast.Ident:
			if !fields[n] && slices.Contains(assigned, n.Name) {
				return true
			}
		}
	}

	return false
}

func isCase(s ast.Stmt) bool {
	switch s.(type) {
	case *ast.CaseClause, *ast.CommClause:
		return true
	}

	return false
}

func parse(path string, src []byte) (*file, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	return &file{File: f, fset: fset, path: path, lines: strings.SplitAfter(string(src), "\n")}, err
}

func proseOf(c *ast.Comment) string {
	if !proseLine.MatchString(c.Text) {
		return ""
	}

	return strings.TrimPrefix(c.Text, "//")
}

func spaceStatements(path string, src []byte) ([]byte, error) {
	f, err := parse(path, src)
	if err != nil {
		return nil, err
	}

	// gofmt lines up the comments on neighboring lines, and a new blank line can part them.
	spaced, _ := f.fixBlankLines()
	return format.Source([]byte(spaced))
}

func statements(n ast.Node) []ast.Stmt {
	switch n := n.(type) {
	case *ast.BlockStmt:
		// The body of a switch or a select is a block too, but it holds cases, which need no blank line between them.
		if len(n.List) > 0 && !isCase(n.List[0]) {
			return n.List
		}
	case *ast.CaseClause:
		return n.Body
	case *ast.CommClause:
		return n.Body
	}

	return nil
}
