package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// kindNames holds the headings of the -comments table.
var kindNames = [numKinds]string{
	packageDoc:    "package",
	exportedDoc:   "exported",
	unexportedDoc: "unexported",
	fieldDoc:      "field",
	inline:        "inline",
	other:         "other",
	testDoc:       "test",
	helper:        "helper",
	example:       "example",
	nonGo:         "non-go",
}

// directive matches a comment that Go reads as a directive, such as //go:embed. No doc holds such a comment.
var directive = regexp.MustCompile(`^//(line |extern |export |[a-z0-9]+:[a-z0-9])`)

// testName matches TestTotal, Test_total and Test, but not Testify, which go test does not run.
var testName = regexp.MustCompile(`^(Test|Benchmark|Fuzz|Example)(\P{Ll}|$)`)

// A commentKind is what a comment documents. Each is a column of the -comments table.
type commentKind int

const (
	packageDoc    commentKind = iota // // Package order takes orders.
	exportedDoc                      // // Total is the sum of o's items.
	unexportedDoc                    // // total skips the items that are out of stock.
	fieldDoc                         // // Paid is true once the bank confirms.
	inline                           // // The bank may confirm twice.
	other                            // //go:embed logo.png
	testDoc                          // // TestTotal checks an order with a discount.
	helper                           // // newOrder returns a paid order.
	example                          // // Output: 7
	nonGo                            // /* The cart floats on a phone. */
	numKinds
)

// codeComments returns the kind of each doc in f, and of each comment in the body of a func.
func codeComments(f *ast.File) map[*ast.CommentGroup]commentKind {
	kinds := map[*ast.CommentGroup]commentKind{f.Doc: packageDoc}
	var bodies []*ast.BlockStmt
	for n := range ast.Preorder(f) {
		switch n := n.(type) {
		case *ast.FuncDecl:
			kinds[n.Doc] = docKind(n.Name)
			if n.Body != nil {
				bodies = append(bodies, n.Body)
			}
		case *ast.FuncLit:
			bodies = append(bodies, n.Body)
		case *ast.GenDecl:
			kinds[n.Doc] = docKind(specNames(n)...)
		case *ast.TypeSpec:
			kinds[n.Doc] = docKind(n.Name)
		case *ast.ValueSpec:
			kinds[n.Doc] = docKind(n.Names...)
		case *ast.Field:
			kinds[n.Doc] = fieldDoc
		}
	}

	// This comes last, because the doc of a type or a variable inside a func is inline too.
	for _, body := range bodies {
		for _, g := range f.Comments {
			if body.Lbrace < g.Pos() && g.End() <= body.Rbrace {
				kinds[g] = inline
			}
		}
	}

	return kinds
}

// commentKinds counts the comment lines of the file at path by kind. lines holds the kind of each line of src.
func commentKinds(path string, src []byte, lines []lineKind) (byKind [numKinds]int) {
	fset := token.NewFileSet()
	// A syntax error can leave comments out of f. Their lines still count, as rest.
	f, _ := parser.ParseFile(fset, path, src, parser.ParseComments|parser.SkipObjectResolution)

	var kinds map[*ast.CommentGroup]commentKind
	var rest commentKind
	switch {
	case strings.HasSuffix(path, "_test.go"):
		kinds, rest = testDocs(f), helper
	case isTest(path):
		rest = helper
	default:
		kinds, rest = codeComments(f), other
	}

	kindOfLine := slices.Repeat([]commentKind{rest}, len(lines))
	// In "/* a */ //nolint:b", the first comment gives the line its kind. Going backward writes that kind last.
	for _, g := range slices.Backward(f.Comments) {
		for _, c := range slices.Backward(g.List) {
			kind, ok := kinds[g]
			if !ok || directive.MatchString(c.Text) {
				kind = rest
			}

			// In a file with CRLF line ends, c.End can fall on a line before the comment's last.
			first := fset.PositionFor(c.Pos(), false).Line
			for l := first; l <= first+strings.Count(c.Text, "\n"); l++ {
				kindOfLine[l] = kind
			}
		}
	}

	for l, line := range lines {
		if line == commentLine {
			byKind[kindOfLine[l]]++
		}
	}

	return byKind
}

// docKind returns the kind of the doc of a declaration of names.
func docKind(names ...*ast.Ident) commentKind {
	switch {
	case len(names) == 0: // import "fmt"
		return other
	case slices.ContainsFunc(names, (*ast.Ident).IsExported):
		return exportedDoc
	}

	return unexportedDoc
}

// isTest reports whether path, a Go file, is a _test.go file, or is in a directory such as repotest.
func isTest(path string) bool {
	// When size runs inside repotest, the path "style.go" does not name that directory.
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}

	return strings.HasSuffix(path, "_test.go") || strings.HasSuffix(filepath.Dir(path), "test")
}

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

// testDocs returns testDoc for the doc of each func in f that go test runs.
func testDocs(f *ast.File) map[*ast.CommentGroup]commentKind {
	kinds := map[*ast.CommentGroup]commentKind{}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil { // go test runs no method.
			continue
		}

		if testName.MatchString(fn.Name.Name) {
			kinds[fn.Doc] = testDoc
		}
	}

	return kinds
}
