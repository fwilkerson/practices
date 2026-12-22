package prose

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/fwilkerson/practices/internal/style"
)

// Internal is the comment that marks a literal which no user sees. It sits on the literal's line, or the line above.
const Internal = "//prose:internal"

// verb matches a verb of a format, such as %s or %[2]d, and the %% that stands for a percent sign.
var verb = regexp.MustCompile(`%[-+# 0]*(\[\d+\])?(\d+|\*)?(\.(\d+|\*)?)?(\[\d+\])?[a-zA-Z%]`)

// Literal is a string constant of a module's code that the program can show a user, at Line of the file at Path.
// Text is the constant's value. Format reports whether a call takes it as a format, such as fmt.Printf's.
type Literal struct {
	Path   string
	Line   int
	Text   string
	Format bool
}

// callable is a func of the module whose parameters may pass text on: a declared func, or a func literal that a
// variable holds.
type callable struct {
	key    string
	params *types.Tuple
	body   *ast.BlockStmt
}

// flow is what the module passes on to text it shows. params holds each parameter that shows text, by its func's
// key, then by its index, with whether it is a format. fields holds each field that shows text, by fieldKey.
type flow struct {
	params map[string]map[int]bool
	fields map[string]bool
}

// listedPackage is what go list prints of a package.
type listedPackage struct {
	ImportPath, Dir, Export string
	GoFiles                 []string
	DepOnly                 bool
}

// loaded is a package of the module, type-checked from its Go files that are not tests.
type loaded struct {
	fset  *token.FileSet
	pkg   *types.Package
	info  *types.Info
	files []*ast.File
}

// shownArg is an expression whose value shows text, and whether it is a format.
type shownArg struct {
	expr   ast.Expr
	format bool
}

// heldBy reports whether state, the text of one state of a capture, holds each of l's fixed parts, in order.
func (l Literal) heldBy(state string) bool {
	for _, part := range l.parts() {
		i := strings.Index(state, part)
		if i < 0 {
			return false
		}

		state = state[i+len(part):]
	}

	return true
}

// parts returns the fixed parts of l's text, each with its runs of space made one space, and no part that is blank.
func (l Literal) parts() []string {
	if !l.Format {
		return slices.DeleteFunc([]string{words(l.Text)}, func(s string) bool { return s == "" })
	}

	var parts []string
	for part := range strings.SplitSeq(verb.ReplaceAllStringFunc(l.Text, func(v string) string {
		return map[bool]string{true: "%", false: "\x00"}[v == "%%"]
	}), "\x00") {
		if part = words(part); part != "" {
			parts = append(parts, part)
		}
	}

	return parts
}

// showsWords reports whether l's fixed parts hold a letter.
func (l Literal) showsWords() bool {
	return strings.ContainsFunc(strings.Join(l.parts(), ""), unicode.IsLetter)
}

// mark adds the parameter of c that obj is, if it is one, to fl. It reports whether fl lacked it, or held it as no
// format where format is true.
func (fl flow) mark(c callable, obj types.Object, format bool) bool {
	for i := range c.params.Len() {
		if c.params.At(i) != obj {
			continue
		}

		was, ok := fl.params[c.key][i]
		if ok && was == (was || format) {
			return false
		}

		if fl.params[c.key] == nil {
			fl.params[c.key] = map[int]bool{}
		}

		fl.params[c.key][i] = was || format
		return true
	}

	return false
}

// markField adds obj to fl's fields, if it is a field. It reports whether fl lacked it.
func (fl flow) markField(obj types.Object) bool {
	key := fieldKey(obj)
	if key == "" || fl.fields[key] {
		return false
	}

	fl.fields[key] = true
	return true
}

// callables returns each callable of l.
func (l loaded) callables() []callable {
	var found []callable
	for _, f := range l.files {
		ast.Inspect(f, func(n ast.Node) bool {
			if fd, ok := n.(*ast.FuncDecl); ok && fd.Body != nil {
				fn := l.info.Defs[fd.Name].(*types.Func)
				found = append(found, callable{l.key(fn), fn.Signature().Params(), fd.Body})
			}

			if id, lit := boundLiteral(n); lit != nil {
				obj := cmp.Or(l.info.Defs[id], l.info.Uses[id])
				params := l.info.Types[lit].Type.(*types.Signature).Params()
				found = append(found, callable{l.key(obj), params, lit.Body})
			}

			return true
		})
	}

	return found
}

// constant returns the value of e, where e is a string constant.
func (l loaded) constant(e ast.Expr) (string, bool) {
	tv := l.info.Types[e]
	if tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}

	return constant.StringVal(tv.Value), true
}

// fieldOf returns the field of st that e, element i of a composite literal of st, sets, and the value e gives it.
// The field is nil where st is no struct.
func (l loaded) fieldOf(st *types.Struct, i int, e ast.Expr) (types.Object, ast.Expr) {
	if kv, ok := e.(*ast.KeyValueExpr); ok {
		if id, ok := kv.Key.(*ast.Ident); ok {
			return l.info.Uses[id], kv.Value
		}

		return nil, nil
	}

	if st == nil || i >= st.NumFields() {
		return nil, nil
	}

	return st.Field(i), e
}

// key names what a call calls: a func by its full name, and a variable that holds a func literal by its place.
func (l loaded) key(obj types.Object) string {
	if fn, ok := obj.(*types.Func); ok {
		return fn.Origin().FullName()
	}

	return "var " + l.fset.PositionFor(obj.Pos(), false).String()
}

// literal returns the literal that a, an expression that shows text, holds, and where it starts. A string constant is
// one literal, at its declaration if it is a constant of l's package. A sum of strings that is no constant is a
// format, whose fixed parts are its constants. ok is false where a holds no constant.
func (l loaded) literal(a shownArg) (at token.Pos, lit Literal, ok bool) {
	if text, ok := l.constant(a.expr); ok {
		at = a.expr.Pos()
		if c, ok := l.info.Uses[identOf(a.expr)].(*types.Const); ok && c.Pkg() == l.pkg {
			at = c.Pos()
		}

		return at, Literal{Text: text, Format: a.format}, true
	}

	var text strings.Builder
	var add func(e ast.Expr)
	add = func(e ast.Expr) {
		if s, ok := l.constant(e); ok {
			at = cmp.Or(at, e.Pos())
			text.WriteString(strings.ReplaceAll(s, "%", "%%"))
		} else if b, ok := ast.Unparen(e).(*ast.BinaryExpr); ok && b.Op == token.ADD {
			add(b.X)
			add(b.Y)
		} else {
			text.WriteString("%v")
		}
	}

	add(a.expr)
	return at, Literal{Text: text.String(), Format: true}, at.IsValid()
}

// literals returns each literal of l that counts, with its path from root.
func (l loaded) literals(fl flow, root string) []Literal {
	var lits []Literal
	seen := map[token.Pos]int{}
	for _, f := range l.files {
		src, _ := os.ReadFile(l.fset.File(f.Pos()).Name())
		if style.Generated(src) {
			continue
		}

		internal := internalLines(l.fset, f)
		ast.Inspect(f, func(n ast.Node) bool {
			for _, a := range l.sinks(n, fl) {
				at, lit, ok := l.literal(a)
				pos := l.fset.PositionFor(at, false)
				switch {
				case !ok, internal[pos.Line], internal[pos.Line-1], !lit.showsWords():
				case seen[at] > 0:
					lits[seen[at]-1].Format = lits[seen[at]-1].Format || lit.Format
				default:
					lit.Path, lit.Line = pos.Filename, pos.Line
					if rel, err := filepath.Rel(root, pos.Filename); err == nil {
						lit.Path = filepath.ToSlash(rel)
					}

					lits = append(lits, lit)
					seen[at] = len(lits)
				}
			}

			return true
		})
	}

	return lits
}

// passOn adds to fl each parameter that one of l's callables passes on unchanged to text it shows. It adds each field
// that such text reads too. It reports whether it added one.
func (l loaded) passOn(fl flow) bool {
	added := false
	for _, c := range l.callables() {
		ast.Inspect(c.body, func(n ast.Node) bool {
			for _, a := range l.sinks(n, fl) {
				for _, e := range operands(a.expr) {
					added = fl.mark(c, l.info.Uses[identOf(e)], a.format) || added
					if sel, ok := ast.Unparen(e).(*ast.SelectorExpr); ok {
						added = fl.markField(l.info.Uses[sel.Sel]) || added
					}
				}
			}

			return true
		})
	}

	return added
}

// shownArgs returns each argument of call that shows text.
func (l loaded) shownArgs(call *ast.CallExpr, fl flow) []shownArg {
	var obj types.Object
	switch fn := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		obj = l.info.Uses[fn]
	case *ast.SelectorExpr:
		obj = l.info.Uses[fn.Sel]
	}

	if b, ok := obj.(*types.Builtin); ok && slices.Contains([]string{"panic", "print", "println"}, b.Name()) {
		var args []shownArg
		for _, a := range call.Args {
			args = append(args, shownArg{expr: a})
		}

		return args
	}

	sig, ok := typeOf(obj).(*types.Signature)
	if !ok || sig.Params().Len() == 0 {
		return nil
	}

	var args []shownArg
	for i, a := range call.Args {
		at := min(i, sig.Params().Len()-1)
		param := sig.Params().At(at)
		format, passed := fl.params[l.key(obj)][at]
		if passed || showsText(obj, param) {
			args = append(args, shownArg{expr: a, format: format || param.Name() == "format"})
		}
	}

	return args
}

// sinks returns each expression of n whose value shows text. Such an expression is an argument of a call that shows
// text. It may also be the value that a composite literal or an assignment gives a field that shows text.
func (l loaded) sinks(n ast.Node, fl flow) []shownArg {
	var args []shownArg
	switch n := n.(type) {
	case *ast.CallExpr:
		return l.shownArgs(n, fl)
	case *ast.CompositeLit:
		st, _ := l.info.Types[n].Type.Underlying().(*types.Struct)
		for i, e := range n.Elts {
			field, value := l.fieldOf(st, i, e)
			if field != nil && fl.fields[fieldKey(field)] {
				args = append(args, shownArg{expr: value})
			}
		}
	case *ast.AssignStmt:
		if len(n.Rhs) != len(n.Lhs) {
			break
		}

		for i, lhs := range n.Lhs {
			if sel, ok := lhs.(*ast.SelectorExpr); ok && fl.fields[fieldKey(l.info.Uses[sel.Sel])] {
				args = append(args, shownArg{expr: n.Rhs[i]})
			}
		}
	}

	return args
}

// Unshown returns each literal of the module at root that counts as a message, and those of them that no capture
// holds. The doc of command prose states what counts, and when a capture holds one.
func Unshown(root string) (counted, unshown []Literal, err error) {
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, nil, err
	}

	pkgs, err := loadModule(root)
	if err != nil {
		return nil, nil, err
	}

	fl := flow{params: map[string]map[int]bool{}, fields: map[string]bool{}}
	for flowed := true; flowed; {
		flowed = false
		for _, p := range pkgs {
			flowed = p.passOn(fl) || flowed
		}
	}

	captures, err := readCaptures(root)
	for _, p := range pkgs {
		for _, l := range p.literals(fl, root) {
			counted = append(counted, l)
			if !slices.ContainsFunc(captures, l.heldBy) {
				unshown = append(unshown, l)
			}
		}
	}

	byPlace := func(a, b Literal) int { return cmp.Or(strings.Compare(a.Path, b.Path), a.Line-b.Line) }
	slices.SortFunc(counted, byPlace)
	slices.SortFunc(unshown, byPlace)
	return counted, unshown, err
}

// boundLiteral returns the variable and the func literal of n, where n gives one variable a func literal, as in
// fail := func(...) {...}. lit is nil where n does not.
func boundLiteral(n ast.Node) (id *ast.Ident, lit *ast.FuncLit) {
	var lhs, rhs []ast.Expr
	switch n := n.(type) {
	case *ast.AssignStmt:
		lhs, rhs = n.Lhs, n.Rhs
	case *ast.ValueSpec:
		lhs, rhs = []ast.Expr{}, n.Values
		for _, name := range n.Names {
			lhs = append(lhs, name)
		}
	}

	if len(lhs) != 1 || len(rhs) != 1 {
		return nil, nil
	}

	id, _ = lhs[0].(*ast.Ident)
	lit, _ = rhs[0].(*ast.FuncLit)
	if id == nil {
		return nil, nil
	}

	return id, lit
}

// check parses and type-checks the Go files of p that are not tests.
func check(fset *token.FileSet, imp types.Importer, p listedPackage) (loaded, error) {
	l := loaded{fset: fset, info: &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
		Uses: map[*ast.Ident]types.Object{},
	}}
	for _, name := range p.GoFiles {
		f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, parser.ParseComments)
		if err != nil {
			return l, err
		}

		l.files = append(l.files, f)
	}

	var err error
	l.pkg, err = (&types.Config{Importer: imp}).Check(p.ImportPath, fset, l.files, l.info)
	return l, err
}

// fieldKey names a field by its package and its name. It is "" for an object that is no field.
func fieldKey(obj types.Object) string {
	if v, ok := obj.(*types.Var); !ok || !v.IsField() {
		return ""
	}

	return obj.Pkg().Path() + "." + obj.Name()
}

// identOf returns e as an identifier, or nil where it is none.
func identOf(e ast.Expr) *ast.Ident {
	id, _ := ast.Unparen(e).(*ast.Ident)
	return id
}

// internalLines returns the lines of f that hold the comment Internal.
func internalLines(fset *token.FileSet, f *ast.File) map[int]bool {
	lines := map[int]bool{}
	for _, g := range f.Comments {
		for _, c := range g.List {
			if c.Text == Internal {
				lines[fset.PositionFor(c.Pos(), false).Line] = true
			}
		}
	}

	return lines
}

// loadModule type-checks each package of the module at root. go list -export compiles each package that one
// imports, and the type check reads what it wrote.
func loadModule(root string) ([]loaded, error) {
	cmd := exec.Command("go", "list", "-e", "-export", "-deps",
		"-json=ImportPath,Dir,Export,GoFiles,DepOnly", "./...")
	cmd.Dir = root
	var failed strings.Builder
	cmd.Stderr = &failed
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w\n%s", err, failed.String())
	}

	var listed []listedPackage
	for dec := json.NewDecoder(strings.NewReader(string(out))); ; {
		var p listedPackage
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}

		listed = append(listed, p)
	}

	exports := map[string]string{}
	for _, p := range listed {
		exports[p.ImportPath] = p.Export
	}

	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) { return os.Open(exports[path]) })
	var pkgs []loaded
	for _, p := range listed {
		if p.DepOnly {
			continue
		}

		l, err := check(fset, imp, p)
		if err != nil {
			return nil, err
		}

		pkgs = append(pkgs, l)
	}

	return pkgs, nil
}

// operands returns the operands of e, a sum of strings, or e alone where it is no sum.
func operands(e ast.Expr) []ast.Expr {
	if b, ok := ast.Unparen(e).(*ast.BinaryExpr); ok && b.Op == token.ADD {
		return append(operands(b.X), operands(b.Y)...)
	}

	return []ast.Expr{e}
}

// showsText reports whether param, a parameter of obj, shows text. obj is then a func of the standard library that
// prints, or that makes an error or a usage.
func showsText(obj types.Object, param *types.Var) bool {
	fn, ok := obj.(*types.Func)
	if !ok || fn.Pkg() == nil {
		return false
	}

	name := fn.Name()
	switch fn.Pkg().Path() {
	case "fmt":
		return regexp.MustCompile(`^[FS]?[Pp]rint|^Errorf$`).MatchString(name)
	case "errors":
		return name == "New"
	case "log":
		return regexp.MustCompile(`^(Print|Fatal|Panic)|^SetPrefix$`).MatchString(name)
	case "testing":
		return regexp.MustCompile(`^(Error|Fatal|Skip|Log)f?$`).MatchString(name)
	case "net/http":
		return name == "Error" && param.Name() == "error"
	case "flag":
		return param.Name() == "usage"
	}

	return false
}

// typeOf returns the underlying type of obj, or nil for no object.
func typeOf(obj types.Object) types.Type {
	if obj == nil {
		return nil
	}

	return obj.Type().Underlying()
}
