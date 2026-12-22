package style

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	outOfOrder  = "%s is out of order: it goes above %s. Run go tool style to fix the order."
	standsAlone = "the file is out of order, and this comment stands alone, so style cannot tell which declaration " +
		"it belongs to. Join the comment to a declaration or delete it, then run go tool style."
)

type declaration struct {
	decl       ast.Decl
	place      place
	start, end token.Pos // From the doc comment through a trailing comment, like this one.
	cluster    int       // The same number for declarations written with no blank line between them.
}

// The parts of a type, from top to bottom.
type part int

const (
	definition     part = iota // type state int
	constants                  // const open state = iota
	constructors               // func NewCart() *Cart
	publicMethods              // func (c *Cart) Add(l Line)
	privateMethods             // func (c *Cart) price(l Line) int
)

type place struct {
	section  section
	typeName string
	part     part
	name     string
}

// The sections of a file, from top to bottom.
type section int

const (
	values       section = iota // Variables and constants, except the constants of a type in this file.
	types                       // Each type, then its constants.
	mains                       // In a main package: init, then main.
	tests                       // In a test file: the functions that go test runs.
	methods                     // Each type's constructors, then its public methods, then its private ones.
	publicFuncs                 // Every other public function.
	privateFuncs                // Every other private function.
)

func blockPlace(block *ast.GenDecl, blockOf map[string]string) place {
	if block.Tok == token.TYPE {
		return place{section: types, typeName: firstName(block)}
	}

	if block.Tok == token.CONST && len(block.Specs) > 0 {
		if t, ok := block.Specs[0].(*ast.ValueSpec).Type.(*ast.Ident); ok && blockOf[t.Name] != "" {
			return place{section: types, typeName: blockOf[t.Name], part: constants}
		}
	}

	// Go sets variables in the order they are written, so sorting them by name could change what the program does.
	return place{section: values}
}

func comparePlaces(d, e declaration) int {
	p, q := d.place, e.place
	return cmp.Or(cmp.Compare(p.section, q.section), cmp.Compare(p.typeName, q.typeName), cmp.Compare(p.part, q.part),
		cmp.Compare(p.name, q.name))
}

func declarations(f *ast.File, line func(token.Pos) int, isTest bool) []declaration {
	blockOf := typeBlocks(f)
	var decls []declaration
	for _, decl := range f.Decls {
		d := declaration{decl: decl, start: decl.Pos(), end: decl.End()}
		var doc *ast.CommentGroup
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			doc, d.place = decl.Doc, funcPlace(decl, f.Name.Name, isTest, blockOf)
		case *ast.GenDecl:
			if decl.Tok == token.IMPORT {
				continue
			}

			doc, d.place = decl.Doc, blockPlace(decl, blockOf)
		}

		if doc != nil {
			d.start = doc.Pos()
		}

		for _, c := range f.Comments {
			if c.Pos() >= decl.End() && line(c.Pos()) == line(decl.End()) {
				d.end = c.End()
			}
		}

		decls = append(decls, d)
	}

	return decls
}

func firstName(block *ast.GenDecl) string {
	if len(block.Specs) == 0 {
		return ""
	}

	switch spec := block.Specs[0].(type) {
	case *ast.TypeSpec:
		return spec.Name.Name
	case *ast.ValueSpec:
		return spec.Names[0].Name
	}

	return ""
}

// The receiver in "func (s *Set[T]) Add()" gives "Set". The result in "func NewReader() io.Reader" gives "".
func firstTypeName(fields *ast.FieldList) string {
	if fields.NumFields() == 0 {
		return ""
	}

	t := fields.List[0].Type
	for {
		switch x := t.(type) {
		case *ast.Ident:
			return x.Name
		case *ast.StarExpr:
			t = x.X
		case *ast.ParenExpr:
			t = x.X
		case *ast.IndexExpr:
			t = x.X
		case *ast.IndexListExpr:
			t = x.X
		default:
			return ""
		}
	}
}

func funcPlace(fn *ast.FuncDecl, pkg string, isTest bool, blockOf map[string]string) place {
	name, result := fn.Name.Name, firstTypeName(fn.Type.Results)
	_, resultInFile := blockOf[result]
	switch {
	case fn.Recv != nil && fn.Name.IsExported():
		return place{methods, firstTypeName(fn.Recv), publicMethods, name}
	case fn.Recv != nil:
		return place{methods, firstTypeName(fn.Recv), privateMethods, name}
	case pkg == "main" && slices.Contains([]string{"init", "main"}, name):
		return place{section: mains, name: name}
	case isTest && runsAsTest(name):
		return place{section: tests, name: name}
	case strings.HasPrefix(name, "New") && resultInFile:
		return place{methods, result, constructors, name}
	case fn.Name.IsExported():
		return place{section: publicFuncs, name: name}
	}

	return place{section: privateFuncs, name: name}
}

func loneComment(f *ast.File, decls []declaration) *ast.CommentGroup {
	for _, c := range f.Comments {
		if c.Pos() < decls[0].start {
			continue // A comment under the imports stays there.
		}

		attached := func(d declaration) bool { return d.start <= c.Pos() && c.Pos() < d.end }
		if !slices.ContainsFunc(decls, attached) {
			return c
		}
	}

	return nil
}

func orderProblems(f *ast.File, line func(token.Pos) int, isTest bool) []Problem {
	decls := declarations(f, line, isTest)
	if slices.IsSortedFunc(decls, comparePlaces) {
		return nil
	}

	if c := loneComment(f, decls); c != nil {
		return []Problem{{Line: line(c.Pos()), Msg: standsAlone}}
	}

	for i, d := range decls {
		for _, prev := range decls[:i] {
			if comparePlaces(d, prev) < 0 {
				msg := fmt.Sprintf(outOfOrder, title(d.decl), title(prev.decl))
				return []Problem{{Line: line(d.decl.Pos()), Msg: msg, Fixed: true}}
			}
		}
	}

	return nil
}

func runsAsTest(name string) bool {
	for _, prefix := range []string{"Test", "Benchmark", "Fuzz", "Example"} {
		if rest, ok := strings.CutPrefix(name, prefix); ok {
			// go test runs TestAdd and Test_add, but not Testing.
			first, _ := utf8.DecodeRuneInString(rest)
			return !unicode.IsLower(first)
		}
	}

	return false
}

func sortDeclarations(src []byte, isTest bool) ([]byte, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	line := func(p token.Pos) int { return fset.PositionFor(p, false).Line }
	decls := declarations(f, line, isTest)
	if slices.IsSortedFunc(decls, comparePlaces) || loneComment(f, decls) != nil {
		return src, nil
	}

	for i := 1; i < len(decls); i++ {
		decls[i].cluster = decls[i-1].cluster
		if line(decls[i].start)-line(decls[i-1].end) > 1 {
			decls[i].cluster++
		}
	}

	offset := fset.File(f.FileStart).Offset
	sorted := slices.Clone(src[:offset(decls[0].start)])
	slices.SortStableFunc(decls, comparePlaces)
	for i, d := range decls {
		if i > 0 && d.cluster != decls[i-1].cluster {
			sorted = append(sorted, '\n')
		}

		sorted = append(sorted, src[offset(d.start):offset(d.end)]...)
		sorted = append(sorted, '\n')
	}

	// gofmt pads "func b()    {}" to line up with a longer func next to it, and sorting can part the two.
	return format.Source(sorted)
}

// "func _ is out of order" says more than "_ is out of order".
func title(decl ast.Decl) string {
	keyword, name := "func", ""
	switch decl := decl.(type) {
	case *ast.GenDecl:
		keyword, name = decl.Tok.String(), firstName(decl)
	case *ast.FuncDecl:
		name = decl.Name.Name
		if t := firstTypeName(decl.Recv); t != "" {
			name = t + "." + name
		}
	}

	if name == "" || name == "_" {
		return strings.TrimSpace(keyword + " " + name)
	}

	return name
}

// A block such as type ( a; b ) sorts by its first name, a. So typeBlocks maps b to a, which puts the constants of b
// right below the block.
func typeBlocks(f *ast.File) map[string]string {
	blockOf := map[string]string{}
	for _, decl := range f.Decls {
		if block, ok := decl.(*ast.GenDecl); ok && block.Tok == token.TYPE {
			for _, spec := range block.Specs {
				blockOf[spec.(*ast.TypeSpec).Name.Name] = firstName(block)
			}
		}
	}

	return blockOf
}
