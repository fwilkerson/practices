package repotest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/claim"
	"github.com/fwilkerson/practices/internal/style"
)

// nameSpan finds a code span that could be a Go name, such as `Order` or `order.Order.Pay`.
var nameSpan = regexp.MustCompile("`([A-Za-z]\\w*(?:\\.[A-Za-z]\\w*)*)`")

// goNames holds the names that the repository's Go code declares. A method Pay of Order in package order is there as
// Pay, Order.Pay, order.Pay and order.Order.Pay.
type goNames struct {
	declared, packages map[string]bool
}

// allows reports whether a doc may hold name in a code span.
func (g goNames) allows(name string) bool {
	first, _, _ := strings.Cut(name, ".")
	switch {
	// Such as order, HTTP and README.md.
	case name == strings.ToLower(name), name == strings.ToUpper(name), strings.HasSuffix(name, ".md"):
		return true
	// Such as http.Get, from a package outside the repository.
	case first == strings.ToLower(first) && !g.packages[first]:
		return true
	}

	return g.declared[name]
}

// Names fails t for each Go name in your Markdown files that the repository's code does not declare. It finds a doc
// that still names a func you renamed or deleted. Each of docs is a path or a glob, such as "README.md" or
// ".claude/agents/*.md", and must match a file.
//
// Names reads only code spans, such as `Order`, and no fenced code block. Write a method or a field as `Pay`,
// `Order.Pay` or `order.Order.Pay`. Names skips a word in lower case or in capitals, and the name of a Markdown file.
// It also skips a name from a package outside the repository, such as `http.Get`.
func Names(t testing.TB, docs ...string) {
	t.Helper()
	known, err := readGoNames()
	claim.Must(t, err)

	for _, d := range readDocs(t, docs) {
		for i, line := range unfenced(d.text) {
			for _, m := range nameSpan.FindAllStringSubmatch(line, -1) {
				if !known.allows(m[1]) {
					t.Errorf("%s:%d: `%s` names nothing in this repository. Fix it, or write it in words.",
						d.path, i+1, m[1])
				}
			}
		}
	}
}

// declarations lists the names that f declares at its top level, and each method and field, as Pay and as Order.Pay.
func declarations(f *ast.File) []string {
	var names []string
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			names = append(names, d.Name.Name)
			if d.Recv != nil {
				names = append(names, typeName(d.Recv.List[0].Type)+"."+d.Name.Name)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				names = append(names, specNames(spec)...)
			}
		}
	}

	return names
}

// memberNames lists the fields of a struct type, or the methods of an interface type.
func memberNames(typ ast.Expr) []string {
	var names []string
	var members ast.FieldList
	switch typ := typ.(type) {
	case *ast.StructType:
		members = *typ.Fields
		for _, field := range members.List {
			if isEmbedded := field.Names == nil; isEmbedded {
				names = append(names, typeName(field.Type))
			}
		}
	case *ast.InterfaceType:
		members = *typ.Methods
	}

	for _, field := range members.List {
		for _, n := range field.Names {
			names = append(names, n.Name)
		}
	}

	return names
}

func readGoNames() (goNames, error) {
	names := goNames{declared: map[string]bool{}, packages: map[string]bool{}}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case path == ".":
			return nil // Skips would take the root for a hidden directory.
		case style.Skips(d.Name()):
			if d.IsDir() {
				return filepath.SkipDir
			}

			return nil
		case !strings.HasSuffix(path, ".go"):
			return nil
		}

		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}

		pkg := strings.TrimSuffix(f.Name.Name, "_test")
		names.packages[pkg] = true
		for _, name := range declarations(f) {
			names.declared[name] = true
			names.declared[pkg+"."+name] = true
		}

		return nil
	})

	return names, err
}

// specNames lists the names in one line of a const or var block, or a type with its fields or methods.
func specNames(spec ast.Spec) []string {
	var names []string
	switch s := spec.(type) {
	case *ast.ValueSpec:
		for _, n := range s.Names {
			names = append(names, n.Name)
		}
	case *ast.TypeSpec:
		names = append(names, s.Name.Name)
		for _, member := range memberNames(s.Type) {
			names = append(names, member, s.Name.Name+"."+member)
		}
	}

	return names
}

// typeName is the name alone of a receiver's or an embedded field's type, such as Set for *order.Set[T].
func typeName(typ ast.Expr) string {
	name, _, _ := strings.Cut(strings.TrimPrefix(types.ExprString(typ), "*"), "[")
	return name[strings.LastIndex(name, ".")+1:]
}
