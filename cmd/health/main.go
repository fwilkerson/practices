// Command health finds the functions that are hard to read under a directory, and scores each Go file from 10 to 1:
//
//	$ go tool health .
//	order/order.go:11: Total takes 5 parameters, over 4
//	order/order.go:16: Total has a condition with 2 of && and ||
//	 8  order/order.go
//
// It reads each directory you name, or the working directory by default. It exits 1 if a file scores under 10,
// and lists no file that scores 10. A file starts at 10 and loses points for each function that has:
//
//	              1 point                                            2 points
//	complexity    a cognitive complexity over 15                     32 or more
//	length        over 80 lines of code                              162 or more
//	condition     2 of && and || in one condition of an if,          4 or more
//	              a for or a case
//	parameters    over 4 parameters                                  10 or more
//	duplicate     a body of at least 10 lines and 2 statements that
//	              repeats another's, but for the names and literals
//	pass-through  a body that only hands the parameters on to a
//	              function of the package or a method of the receiver
//
// Cognitive complexity is SonarSource's measure. Each if, for, switch or select costs 1, plus 1 for each level it is
// nested. An else costs 1 at any level. So does a jump to a label, and a chain of one operator, such as a && b && c:
//
//	for _, o := range orders { // 1
//		if o.Paid && !o.Sent { // 2, and 1 for the &&
//			ship(o)
//		} else { // 1
//			skip(o)
//		}
//	}
//
// SonarSource adds up every case of a switch. This command counts only the costliest case, because a reader takes a
// switch one case at a time. For the same reason, only a switch's longest case counts toward a function's length.
//
// A blank line or a line that holds only a // comment is not a line of code. A body can repeat one from any file the
// command reads. Only the copy that the command reads later loses a point.
//
// The command scores test files too, but skips generated files, directories such as testdata and vendor, and
// each name that starts with . or _.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fwilkerson/practices/internal/style"
)

const (
	maxComplexity     = 15
	maxLines          = 80
	maxOperators      = 1
	maxParameters     = 4
	minDuplicateLines = 10
)

type failure struct {
	path   string
	line   int
	msg    string
	points int
}

type source struct {
	fset  *token.FileSet
	file  *ast.File
	path  string
	src   []byte
	lines [][]byte
	uses  map[*ast.Ident]types.Object // What each name refers to. All files share this map.

	// firstByShape holds the first function found with each shape of body, such as "Total at order/order.go:11".
	// A later function with the same shape is a duplicate, and is not stored. All files share this map.
	firstByShape map[string]string
}

func main() {
	log.SetFlags(0)
	log.SetPrefix("health: ")
	flag.Parse()
	roots := flag.Args()
	if len(roots) == 0 {
		roots = []string{"."}
	}

	failures, err := check(roots)
	if err != nil {
		log.Fatal(err)
	}

	lost := map[string]int{}
	for _, f := range failures {
		fmt.Printf("%s:%d: %s\n", f.path, f.line, f.msg)
		lost[f.path] += f.points
	}

	for _, path := range slices.Sorted(maps.Keys(lost)) {
		fmt.Printf("%2d  %s\n", max(10-lost[path], 1), path)
	}

	if len(failures) > 0 {
		os.Exit(1)
	}
}

func (s source) codeLines(n ast.Node) (count int) {
	for _, line := range s.lines[s.position(n.Pos()).Line-1 : s.position(n.End()).Line] {
		if text := bytes.TrimSpace(line); len(text) > 0 && !bytes.HasPrefix(text, []byte("//")) {
			count++
		}
	}

	return count
}

func (s source) failures(fn *ast.FuncDecl) []failure {
	var failures []failure
	fail := func(at token.Pos, points int, format string, args ...any) {
		if points > 0 {
			msg := fn.Name.Name + " " + fmt.Sprintf(format, args...)
			failures = append(failures, failure{s.path, s.position(at).Line, msg, points})
		}
	}

	cost := complexity(0, fn.Body)
	fail(fn.Pos(), pointsLost(cost, maxComplexity), "has a cognitive complexity of %d, over %d", cost, maxComplexity)
	length := s.length(fn)
	fail(fn.Pos(), pointsLost(length, maxLines), "holds %d lines of code, over %d", length, maxLines)
	params := fn.Type.Params.NumFields()
	fail(fn.Pos(), pointsLost(params, maxParameters), "takes %d parameters, over %d", params, maxParameters)
	for _, cond := range conditions(fn.Body) {
		n := operators(cond)
		fail(cond.Pos(), pointsLost(n, maxOperators), "has a condition with %d of && and ||", n)
	}

	if callee := s.passesThroughTo(fn); callee != "" {
		fail(fn.Pos(), 1, "only hands its parameters on to %s", callee)
	}

	if first := s.repeats(fn); first != "" {
		fail(fn.Pos(), 1, "repeats the body of %s", first)
	}

	return failures
}

// isFunc returns true for a name that no file read here declares, such as a function of a generated file.
func (s source) isFunc(name *ast.Ident) bool {
	switch s.uses[name].(type) {
	case nil, *types.Func:
		return true
	}

	return false
}

// isLocal reports whether call calls a function of fn's package or a method of fn's receiver.
func (s source) isLocal(fn *ast.FuncDecl, call *ast.CallExpr) bool {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return s.isFunc(fun)
	case *ast.SelectorExpr:
		x, ok := fun.X.(*ast.Ident)
		return ok && x.Name == receiver(fn) && s.isFunc(fun.Sel)
	}

	return false
}

func (s source) length(fn *ast.FuncDecl) int {
	lines := s.codeLines(fn)
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		_, body := switchParts(n)
		if body == nil {
			return true
		}

		longest := 0
		for _, c := range body.List {
			lines -= s.codeLines(c)
			longest = max(longest, s.codeLines(c))
		}

		lines += longest
		return false // A switch inside a case is part of that case's lines, which are counted by now.
	})

	return lines
}

// passesThroughTo returns the function that fn only hands its parameters on to, or "" if fn does more. Adding a literal
// or another name is not doing more: for func f(a int) { g(a, 0) }, it returns "g".
func (s source) passesThroughTo(fn *ast.FuncDecl) string {
	call := onlyCall(fn.Body)
	if call == nil || !s.isLocal(fn, call) {
		return ""
	}

	var params, passed []string
	for _, p := range fn.Type.Params.List {
		for _, name := range p.Names {
			params = append(params, name.Name)
		}
	}

	for _, arg := range call.Args {
		switch arg := arg.(type) {
		case *ast.Ident:
			if slices.Contains(params, arg.Name) {
				passed = append(passed, arg.Name)
			}
		case *ast.BasicLit:
		default:
			return ""
		}
	}

	slices.Sort(params)
	slices.Sort(passed)
	if len(params) == 0 || !slices.Equal(params, passed) {
		return ""
	}

	return types.ExprString(call.Fun)
}

// position ignores //line directives, which can name a line that is not in the file.
func (s source) position(p token.Pos) token.Position { return s.fset.PositionFor(p, false) }

// repeats returns the first function with the same body as fn, or "" if fn is the first.
func (s source) repeats(fn *ast.FuncDecl) string {
	// One statement can fill many lines and still do little, such as a return of a struct literal.
	if s.codeLines(fn.Body) < minDuplicateLines || len(fn.Body.List) < 2 {
		return ""
	}

	shape := s.shape(fn.Body)
	first, ok := s.firstByShape[shape]
	if !ok {
		s.firstByShape[shape] = fmt.Sprintf("%s at %s:%d", fn.Name.Name, s.path, s.position(fn.Pos()).Line)
	}

	return first
}

// shape returns body's tokens, with only the kind of each name and literal. Both a += 1 and b += 2 give
// "IDENT += INT ;".
func (s source) shape(body *ast.BlockStmt) string {
	text := s.src[s.position(body.Pos()).Offset:s.position(body.End()).Offset]
	var sc scanner.Scanner
	sc.Init(token.NewFileSet().AddFile("", -1, len(text)), text, nil, 0)
	var shape strings.Builder
	for {
		_, tok, _ := sc.Scan()
		if tok == token.EOF {
			return shape.String()
		}

		shape.WriteString(tok.String() + " ")
	}
}

func check(roots []string) ([]failure, error) {
	fset := token.NewFileSet()
	uses := map[*ast.Ident]types.Object{}
	firstByShape := map[string]string{}
	var sources []source
	packages := map[string][]*ast.File{} // By directory and name, since order and order_test can share a directory.
	for _, root := range roots {
		err := style.Walk(root, func(path string, src []byte) error {
			f, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
			if err != nil {
				return err
			}

			key := filepath.Dir(path) + " " + f.Name.Name
			packages[key] = append(packages[key], f)
			sources = append(sources, source{
				fset: fset, file: f, path: path, src: src, lines: bytes.Split(src, []byte("\n")),
				uses: uses, firstByShape: firstByShape,
			})

			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	// Check loads no imports, so each use of one is an error. Without an Error func, Check stops at the first.
	conf := types.Config{Error: func(error) {}}
	for _, files := range packages {
		_, _ = conf.Check("", fset, files, &types.Info{Uses: uses})
	}

	var failures []failure
	for _, s := range sources {
		for _, d := range s.file.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil {
				failures = append(failures, s.failures(fn)...)
			}
		}
	}

	return failures, nil
}

// complexity returns the cognitive complexity of nodes that are nested depth levels deep.
func complexity(depth int, nodes ...ast.Node) (cost int) {
	visit := func(n ast.Node) bool {
		if header, body := switchParts(n); body != nil {
			cost += 1 + depth + complexity(depth, header...) + costliestCase(depth+1, body)
			return false
		}

		switch n := n.(type) {
		case *ast.IfStmt:
			cost += 1 + depth + complexity(depth, n.Init, n.Cond) + complexity(depth+1, n.Body)
			cost += elseCost(depth, n.Else)
			return false
		case *ast.ForStmt:
			cost += 1 + depth + complexity(depth, n.Init, n.Cond, n.Post) + complexity(depth+1, n.Body)
			return false
		case *ast.RangeStmt:
			cost += 1 + depth + complexity(depth, n.X) + complexity(depth+1, n.Body)
			return false
		case *ast.FuncLit:
			cost += complexity(depth+1, n.Body)
			return false
		case *ast.BranchStmt:
			if n.Label != nil {
				cost++
			}
		case *ast.BinaryExpr:
			cost += operatorCost(n)
		}

		return true
	}

	for _, n := range nodes {
		// An optional part of a statement is nil if the source leaves it out, as in an if with no err := f(); part.
		if n != nil {
			ast.Inspect(n, visit)
		}
	}

	return cost
}

func conditions(body *ast.BlockStmt) []ast.Expr {
	var conds []ast.Expr
	for n := range ast.Preorder(body) {
		switch n := n.(type) {
		case *ast.IfStmt:
			conds = append(conds, n.Cond)
		case *ast.ForStmt:
			if n.Cond != nil {
				conds = append(conds, n.Cond)
			}
		case *ast.CaseClause:
			conds = append(conds, n.List...)
		}
	}

	return conds
}

func costliestCase(depth int, body *ast.BlockStmt) (cost int) {
	for _, c := range body.List {
		cost = max(cost, complexity(depth, c))
	}

	return cost
}

func elseCost(depth int, els ast.Stmt) int {
	switch els := els.(type) {
	case *ast.IfStmt:
		return complexity(depth, els) - depth // An else if costs 1, so take back the depth that complexity adds.
	case *ast.BlockStmt:
		return 1 + complexity(depth+1, els)
	}

	return 0
}

func logical(e ast.Expr) (*ast.BinaryExpr, bool) {
	b, ok := ast.Unparen(e).(*ast.BinaryExpr)
	return b, ok && (b.Op == token.LAND || b.Op == token.LOR)
}

func onlyCall(body *ast.BlockStmt) *ast.CallExpr {
	if len(body.List) != 1 {
		return nil
	}

	var e ast.Expr
	switch s := body.List[0].(type) {
	case *ast.ReturnStmt:
		if len(s.Results) == 1 {
			e = s.Results[0]
		}
	case *ast.ExprStmt:
		e = s.X
	}

	call, _ := e.(*ast.CallExpr)
	return call
}

// operatorCost returns what e adds to the complexity, so that a chain of one operator costs 1 in total. Go parses
// a && b && c as (a && b) && c. The && in the parentheses costs 1, and the other one costs 0.
func operatorCost(e *ast.BinaryExpr) int {
	if _, ok := logical(e); !ok {
		return 0
	}

	cost := 1
	for _, operand := range []ast.Expr{e.X, e.Y} {
		if inner, ok := logical(operand); ok && inner.Op == e.Op {
			cost--
		}
	}

	return cost
}

func operators(cond ast.Expr) int {
	if not, ok := ast.Unparen(cond).(*ast.UnaryExpr); ok {
		return operators(not.X)
	}

	b, ok := logical(cond)
	if !ok {
		return 0
	}

	return 1 + operators(b.X) + operators(b.Y)
}

func pointsLost(count, limit int) int {
	leastFailing := limit + 1
	switch {
	case count >= 2*leastFailing:
		return 2
	case count >= leastFailing:
		return 1
	}

	return 0
}

func receiver(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List[0].Names) == 0 {
		return ""
	}

	return fn.Recv.List[0].Names[0].Name
}

func switchParts(n ast.Node) (header []ast.Node, body *ast.BlockStmt) {
	switch s := n.(type) {
	case *ast.SwitchStmt:
		return []ast.Node{s.Init, s.Tag}, s.Body
	case *ast.TypeSwitchStmt:
		return []ast.Node{s.Init, s.Assign}, s.Body
	case *ast.SelectStmt:
		return nil, s.Body
	}

	return nil, nil
}
