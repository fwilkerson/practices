package prose

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

var testName = regexp.MustCompile(`^(Test|Benchmark|Fuzz)`)

const anyTest = ""

// packageSubtests holds the subtests of each package that Stale has read, by directory.
type packageSubtests map[string]subtests

// subtests holds what the Go files of one package say about the names of its subtests.
type subtests struct {
	// names holds a pattern for each string that may name a subtest, as namePattern returns it.
	names []string

	// path matches the names of nested subtests, joined with slashes, as plainName returns them.
	path *regexp.Regexp

	// computed holds each test that calls t.Run with a name that no string gives, such as entry.Name(). It holds
	// anyTest for a helper that does, since any test may call the helper.
	computed map[string]bool
}

// mayHave reports whether test, in the package at dir, may have the subtest whose capture has the path subtest, such as
// pickup/a_late_order.
func (p packageSubtests) mayHave(dir, test, subtest string) (bool, error) {
	s, ok := p[dir]
	if !ok {
		var err error
		if s, err = readSubtests(dir); err != nil {
			return false, err
		}

		p[dir] = s
	}

	if s.computed[test] || s.computed[anyTest] {
		return true, nil
	}

	return s.path.MatchString(plainName(subtest)), nil
}

// read adds what a declaration says to s.
func (s *subtests) read(decl ast.Decl) {
	test := anyTest
	if fn, ok := decl.(*ast.FuncDecl); ok && testName.MatchString(fn.Name.Name) {
		test = fn.Name.Name
		// go test names the subtests of a fuzz test for its corpus, such as seed#0.
		s.computed[test] = strings.HasPrefix(test, "Fuzz")
	}

	for n := range ast.Preorder(decl) {
		// The path of an import names no subtest.
		if _, ok := n.(*ast.ImportSpec); ok {
			return
		}

		if e, ok := n.(ast.Expr); ok {
			if name, ok := namePattern(e); ok {
				s.names = append(s.names, name)
			}
		}

		if call, ok := n.(*ast.CallExpr); ok && runsComputed(call) {
			s.computed[test] = true
		}
	}
}

// calledName returns Run for t.Run(name, f), and "" for a call that names no package or value, such as f(x).
func calledName(call *ast.CallExpr) string {
	if fn, ok := call.Fun.(*ast.SelectorExpr); ok && len(call.Args) > 0 {
		return fn.Sel.Name
	}

	return ""
}

// isComputed reports whether a name in a call of t.Run comes from code that namePattern cannot read. It follows a
// variable to its declaration, such as tc to the table that a loop ranges over.
func isComputed(e ast.Expr) bool {
	if _, ok := namePattern(e); ok {
		return false
	}

	switch e := e.(type) {
	case *ast.BinaryExpr, *ast.CallExpr:
		return true
	case *ast.CompositeLit:
		// The code fills an empty table later.
		return len(e.Elts) == 0
	case *ast.IndexExpr:
		return isComputed(e.X)
	case *ast.ParenExpr:
		return isComputed(e.X)
	case *ast.StarExpr:
		return isComputed(e.X)
	case *ast.UnaryExpr:
		return isComputed(e.X)
	case *ast.SelectorExpr:
		// An x that this file does not declare may be another package, whose strings Stale does not read.
		return isOtherPackage(e.X) || isComputed(e.X)
	case *ast.Ident:
		return e.Obj != nil && isComputedVar(e.Obj)
	}

	return false
}

func isComputedVar(v *ast.Object) bool {
	var names, values []ast.Expr
	switch decl := v.Decl.(type) {
	case *ast.AssignStmt:
		names, values = decl.Lhs, decl.Rhs
	case *ast.ValueSpec:
		for _, name := range decl.Names {
			names = append(names, name)
		}

		values = decl.Values
	default:
		// The callers of a func give its parameter, most often as a string.
		return false
	}

	if len(names) == len(values) {
		i := slices.IndexFunc(names, func(e ast.Expr) bool {
			name, ok := e.(*ast.Ident)
			return ok && name.Name == v.Name
		})

		return i >= 0 && isComputed(values[i])
	}

	// A var with no value gets one later. Two names with one value are a call, or a loop over a table.
	return len(values) == 0 || isComputed(values[0])
}

// isOtherPackage reports whether x in x.Name may be an import, since the file of x does not declare x.
func isOtherPackage(x ast.Expr) bool {
	name, ok := x.(*ast.Ident)
	return ok && name.Obj == nil
}

// namePattern returns a pattern for the plainName of each string that e can be, where e holds text of its own:
//
//	"an empty cart"             anemptycart
//	"cart of " + user           cartof.*
//	fmt.Sprintf("%d items", n)  .*items
func namePattern(e ast.Expr) (string, bool) {
	pattern, isWhole := "", true
	for _, operand := range operands(e) {
		text, ok := textPattern(operand)
		pattern += text
		isWhole = isWhole && ok
	}

	// A pattern such as .* would match the name of each subtest.
	return pattern, isWhole || strings.ContainsFunc(pattern, unicode.IsLetter)
}

// plainName returns the characters of a subtest's name that neither package testing nor [CaptureFile] replaces. So
// "a user's cart" and a_user_s_cart both give auserscart.
func plainName(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || strings.ContainsRune("0123456789/#", r) {
			return r
		}

		return -1
	}, name)
}

func readSubtests(dir string) (subtests, error) {
	s := subtests{computed: map[string]bool{}}
	files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	for _, file := range files {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			return s, err
		}

		for _, decl := range f.Decls {
			s.read(decl)
		}
	}

	// Package testing adds #01 to the second of two equal names.
	name := "(?:" + strings.Join(s.names, "|") + ")(?:#[0-9]+)?"
	var err error
	s.path, err = regexp.Compile("^" + name + "(?:/" + name + ")*$")
	return s, err
}

// runsComputed reports whether a call runs subtests whose names no string of the package gives. Such a call is
// t.Run(entry.Name(), f), or suite.Run(t, s) of another package.
func runsComputed(call *ast.CallExpr) bool {
	if calledName(call) != "Run" || len(call.Args) != 2 {
		return false
	}

	return isOtherPackage(call.Fun.(*ast.SelectorExpr).X) || isComputed(call.Args[0])
}

func stringLiteral(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}

	text, err := strconv.Unquote(lit.Value)
	return text, err == nil
}

// textPattern returns namePattern's pattern for one operand of a sum. isWhole is false if the pattern has a .* in it.
func textPattern(e ast.Expr) (pattern string, isWhole bool) {
	if text, ok := stringLiteral(e); ok {
		return regexp.QuoteMeta(plainName(text)), true
	}

	if call, ok := e.(*ast.CallExpr); ok && calledName(call) == "Sprintf" {
		format, _ := stringLiteral(call.Args[0])
		parts := verb.Split(format, -1)
		for i, part := range parts {
			parts[i] = regexp.QuoteMeta(plainName(part))
		}

		return strings.Join(parts, ".*"), len(parts) == 1 && format != ""
	}

	return ".*", false
}
