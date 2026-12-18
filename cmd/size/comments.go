package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A kind is what a comment line documents. Each kind is a column of the -comments table.
type kind int

const (
	packageDoc kind = iota
	exportedDoc
	unexportedDoc
	fieldDoc
	inline
	other
	testDoc
	helper
	example
	numKinds
)

// kindNames holds the heading of each kind's column.
var kindNames = [numKinds]string{
	"package", "exported", "unexported", "field", "inline", "other", "test", "helper", "example",
}

// directive matches a comment that Go reads as a directive, such as //go:embed. No doc holds such a comment.
var directive = regexp.MustCompile(`^//(line |extern |export |[a-z0-9]+:[a-z0-9])`)

// commentKinds counts the comment lines of the file at path by kind. src is the file's source. The counts add up to
// the comment lines that the func lines counts in src. commentKinds returns the scanner's error for a src that does
// not scan.
func commentKinds(path string, src []byte) (byKind [numKinds]int, err error) {
	left, err := lineKinds(src)
	if err != nil {
		return byKind, err
	}

	// ParseFile's error is dropped. Where src does not parse, f may lack comments, and the last take counts their
	// lines.
	rest, fset := map[bool]kind{false: other, true: helper}[isTest(path)], token.NewFileSet()
	f, _ := parser.ParseFile(fset, path, src, parser.ParseComments|parser.SkipObjectResolution)
	if f != nil {
		kindOf := classify(f, path)
		for _, g := range f.Comments {
			for _, c := range g.List {
				k := kindOf(g)
				if directive.MatchString(c.Text) {
					k = rest
				}

				// A comment ends at its last line break, as in lineKinds. c.End is short of it in a file with CRLF
				// line ends.
				first := fset.PositionFor(c.Pos(), false).Line
				byKind[k] += take(left, first, first+strings.Count(c.Text, "\n"))
			}
		}
	}

	byKind[rest] += take(left, 1, len(left)-1)

	return byKind, nil
}

// take returns how many of the lines first to last are comment lines in left. It clears each one, so that no line
// counts twice.
func take(left []int, first, last int) (n int) {
	for l := first; l <= last; l++ {
		if left[l] == commentLine {
			n, left[l] = n+1, 0
		}
	}

	return n
}

// classify returns a func that returns the kind of a comment group of f, the file at path. In a test file, a group is
// a testDoc or a helper.
func classify(f *ast.File, path string) func(*ast.CommentGroup) kind {
	docs, bodies := declDocs(f, strings.HasSuffix(path, "_test.go"))
	if isTest(path) {
		return func(g *ast.CommentGroup) kind {
			if k, ok := docs[g]; ok && k == testDoc {
				return testDoc
			}

			return helper
		}
	}

	return func(g *ast.CommentGroup) kind {
		k, ok := docs[g]
		switch {
		case within(bodies, g):
			return inline
		case ok:
			return k
		}

		return other
	}
}

// declDocs returns the kind of each doc comment in f, and the body of each func in f. With goTest, the doc of a func
// that testFunc reports is a testDoc. The caller sets goTest for a _test.go file, since go test reads no other file.
func declDocs(f *ast.File, goTest bool) (map[*ast.CommentGroup]kind, []*ast.BlockStmt) {
	docs, bodies := map[*ast.CommentGroup]kind{f.Doc: packageDoc}, []*ast.BlockStmt{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			docs[n.Doc] = named(n.Name)
			if goTest && testFunc(n) {
				docs[n.Doc] = testDoc
			}

			if n.Body != nil {
				bodies = append(bodies, n.Body)
			}
		case *ast.FuncLit:
			bodies = append(bodies, n.Body)
		case *ast.GenDecl:
			docs[n.Doc] = named(specNames(n)...)
		case *ast.TypeSpec:
			docs[n.Doc] = named(n.Name)
		case *ast.ValueSpec:
			docs[n.Doc] = named(n.Names...)
		case *ast.Field:
			docs[n.Doc] = fieldDoc
		}

		return true
	})

	delete(docs, nil)

	return docs, bodies
}

// specNames returns the name of each type, variable and constant that d declares.
func specNames(d *ast.GenDecl) (names []*ast.Ident) {
	for _, s := range d.Specs {
		switch s := s.(type) {
		case *ast.TypeSpec:
			names = append(names, s.Name)
		case *ast.ValueSpec:
			names = append(names, s.Names...)
		}
	}

	return names
}

// named returns exportedDoc when one of names is exported, and unexportedDoc when none is. With no name, as for an
// import, it returns other.
func named(names ...*ast.Ident) kind {
	switch {
	case len(names) == 0:
		return other
	case slices.ContainsFunc(names, (*ast.Ident).IsExported):
		return exportedDoc
	}

	return unexportedDoc
}

// testFunc reports whether d is named as go test names a test, a benchmark, a fuzz test or an example. Such a func
// has no receiver. Its name is Test, Benchmark, Fuzz or Example, and a lowercase letter never follows that word.
func testFunc(d *ast.FuncDecl) bool {
	for _, word := range []string{"Test", "Benchmark", "Fuzz", "Example"} {
		rest, ok := strings.CutPrefix(d.Name.Name, word)
		first, _ := utf8.DecodeRuneInString(rest)
		if ok && !unicode.IsLower(first) {
			return d.Recv == nil
		}
	}

	return false
}

// within reports whether g sits inside one of bodies.
func within(bodies []*ast.BlockStmt, g *ast.CommentGroup) bool {
	return slices.ContainsFunc(bodies, func(b *ast.BlockStmt) bool { return b.Lbrace < g.Pos() && g.End() <= b.Rbrace })
}

// isTest reports whether path names a test file: a _test.go file, or a file of a directory whose name ends in test.
// A relative path counts from the working directory, so its directory has a name even when path holds none.
func isTest(path string) bool {
	dir := filepath.Dir(path)
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}

	return strings.HasSuffix(path, "_test.go") || strings.HasSuffix(filepath.Base(dir), "test")
}
