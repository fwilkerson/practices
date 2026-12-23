package prose

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/fwilkerson/practices/internal/gocmd"
	"github.com/fwilkerson/practices/internal/style"
)

// Internal is a comment that keeps a message out of what [Unshown] returns. Write it for a message that no user sees,
// at the end of the message's line, or alone on the line above:
//
//	log.Printf("cache miss: %s", key) //prose:internal
const Internal = "//prose:internal"

// verb matches a verb of package fmt, such as %d, %-8s, %[1]q or %%.
var verb = regexp.MustCompile(`%[-+# 0]*(\[\d+\])?(\d+|\*)?(\.(\d+|\*)?)?(\[\d+\])?[a-zA-Z%]`)

// Literal is a message in the code, such as "no order %d" in fmt.Errorf("no order %d", id). Where the message is
// a constant of the same package, Path and Line say where the constant is declared.
type Literal struct {
	Path   string // from the root given to Unshown, with slashes
	Line   int
	Text   string // "hello, %v!" for "hello, " + name + "!"
	Format bool   // true if Text is a format, where %d stands for any text
}

type function struct {
	key    string
	params *types.Tuple
	body   *ast.BlockStmt
}

type listedPackage struct {
	ImportPath, Dir, Export string
	GoFiles, CgoFiles       []string
	DepOnly                 bool
}

type paramKey struct {
	function string
	index    int
}

type shownExpr struct {
	expr     ast.Expr
	isFormat bool
}

// shownVars holds the parameters and fields whose text ends up on the user's screen, such as msg here:
//
//	func warn(msg string) { fmt.Println("warning: " + msg) }
type shownVars struct {
	params map[paramKey]bool // true for a format, such as the one of fmt.Errorf
	fields map[string]bool
}

type typedPackage struct {
	fset  *token.FileSet
	types *types.Package
	info  *types.Info
	files []*ast.File
}

func (l Literal) hasLetter() bool {
	return strings.ContainsFunc(strings.Join(l.parts(), ""), unicode.IsLetter)
}

func (l Literal) heldBy(state string) bool {
	for _, part := range l.parts() {
		_, rest, found := strings.Cut(state, part)
		if !found {
			return false
		}

		state = rest
	}

	return true
}

// parts returns "no order", "in" and "" for the format "no order %d in %s".
func (l Literal) parts() []string {
	parts := []string{l.Text}
	if l.Format {
		const cut = "\x00"
		text := verb.ReplaceAllStringFunc(l.Text, func(v string) string {
			if v == "%%" {
				return "%"
			}

			return cut
		})

		parts = strings.Split(text, cut)
	}

	for i, part := range parts {
		parts[i] = singleSpaced(part)
	}

	return parts
}

func (s shownVars) addField(key string) (added bool) {
	if key == "" || s.fields[key] {
		return false
	}

	s.fields[key] = true
	return true
}

func (s shownVars) addParam(fn function, obj types.Object, isFormat bool) (added bool) {
	for i := range fn.params.Len() {
		if fn.params.At(i) == obj {
			key := paramKey{fn.key, i}
			wasFormat, known := s.params[key]
			s.params[key] = wasFormat || isFormat
			return !known || isFormat && !wasFormat
		}
	}

	return false
}

func (p typedPackage) addShownVars(shown shownVars) (added bool) {
	for _, fn := range p.functions() {
		for _, e := range p.shownExprs(fn.body, shown) {
			for _, operand := range operands(e.expr) {
				obj := p.object(operand)
				added = shown.addParam(fn, obj, e.isFormat) || added
				added = shown.addField(fieldKey(obj)) || added
			}
		}
	}

	return added
}

func (p typedPackage) constantText(e ast.Expr) (string, bool) {
	value := p.info.Types[e].Value
	if value == nil || value.Kind() != constant.String {
		return "", false
	}

	return constant.StringVal(value), true
}

func (p typedPackage) functions() []function {
	var found []function
	for _, f := range p.files {
		for n := range ast.Preorder(f) {
			if decl, ok := n.(*ast.FuncDecl); ok && decl.Body != nil {
				fn := p.info.Defs[decl.Name].(*types.Func)
				found = append(found, function{p.key(fn), fn.Signature().Params(), decl.Body})
			}

			// No call can reach a func that is assigned to _.
			if name, lit := namedFuncLit(n); lit != nil && name.Name != "_" {
				obj := cmp.Or(p.info.Defs[name], p.info.Uses[name])
				params := p.info.Types[lit].Type.(*types.Signature).Params()
				found = append(found, function{p.key(obj), params, lit.Body})
			}
		}
	}

	return found
}

// key returns a string because go/types has two objects for an imported function. One is in the package that declares
// the function, and one in the package that imports it.
func (p typedPackage) key(obj types.Object) string {
	if fn, ok := obj.(*types.Func); ok {
		return fn.Origin().FullName()
	}

	return "var " + p.fset.PositionFor(obj.Pos(), false).String()
}

func (p typedPackage) literal(e shownExpr) (token.Pos, Literal) {
	if text, ok := p.constantText(e.expr); ok {
		pos := e.expr.Pos()
		if c, ok := p.object(e.expr).(*types.Const); ok && c.Pkg() == p.types {
			pos = c.Pos()
		}

		return pos, Literal{Text: text, Format: e.isFormat}
	}

	var (
		pos    token.Pos
		format strings.Builder
	)
	for _, operand := range operands(e.expr) {
		text, ok := p.constantText(operand)
		if !ok {
			format.WriteString("%v")
			continue
		}

		pos = cmp.Or(pos, operand.Pos())
		if !e.isFormat {
			text = strings.ReplaceAll(text, "%", "%%")
		}

		format.WriteString(text)
	}

	return pos, Literal{Text: format.String(), Format: true}
}

func (p typedPackage) literals(shown shownVars) []Literal {
	var lits []Literal
	indexes := map[token.Pos]int{}
	for _, f := range p.files {
		src, _ := os.ReadFile(p.fset.File(f.Pos()).Name())
		if style.Generated(src) {
			continue
		}

		internal := internalLines(string(src))
		for _, e := range p.shownExprs(f, shown) {
			pos, lit := p.literal(e)
			at := p.fset.PositionFor(pos, false)
			if internal[at.Line] || !lit.hasLetter() {
				continue
			}

			// Two calls may show the same constant.
			if i, ok := indexes[pos]; ok {
				lits[i].Format = lits[i].Format || lit.Format
				continue
			}

			lit.Path, lit.Line = at.Filename, at.Line
			indexes[pos] = len(lits)
			lits = append(lits, lit)
		}
	}

	return lits
}

func (p typedPackage) object(e ast.Expr) types.Object {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		return p.info.Uses[e]
	case *ast.SelectorExpr:
		return p.info.Uses[e.Sel]
	}

	return nil
}

func (p typedPackage) shownArgs(call *ast.CallExpr, shown shownVars) []shownExpr {
	obj := p.object(call.Fun)
	if obj == nil {
		return nil
	}

	var args []shownExpr
	if b, ok := obj.(*types.Builtin); ok && slices.Contains([]string{"panic", "print", "println"}, b.Name()) {
		for _, arg := range call.Args {
			args = append(args, shownExpr{expr: arg})
		}

		return args
	}

	sig, ok := obj.Type().Underlying().(*types.Signature)
	if !ok || sig.Params().Len() == 0 {
		return nil
	}

	for i, arg := range call.Args {
		// Each argument of a variadic parameter belongs to the last parameter.
		index := min(i, sig.Params().Len()-1)
		param := sig.Params().At(index)
		isFormat, passedOn := shown.params[paramKey{p.key(obj), index}]
		if passedOn || showsText(obj, param) {
			args = append(args, shownExpr{arg, isFormat || param.Name() == "format"})
		}
	}

	return args
}

func (p typedPackage) shownExprs(root ast.Node, shown shownVars) []shownExpr {
	var exprs []shownExpr
	addIfShown := func(field types.Object, value ast.Expr) {
		if shown.fields[fieldKey(field)] {
			exprs = append(exprs, shownExpr{expr: value})
		}
	}

	for n := range ast.Preorder(root) {
		switch n := n.(type) {
		case *ast.CallExpr:
			exprs = append(exprs, p.shownArgs(n, shown)...)
		case *ast.CompositeLit:
			st, _ := p.info.Types[n].Type.Underlying().(*types.Struct)
			for i, elt := range n.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					name, _ := kv.Key.(*ast.Ident)
					addIfShown(p.info.Uses[name], kv.Value)
				} else if st != nil {
					addIfShown(st.Field(i), elt)
				}
			}
		case *ast.AssignStmt:
			if len(n.Lhs) == len(n.Rhs) {
				for i, target := range n.Lhs {
					addIfShown(p.object(target), n.Rhs[i])
				}
			}
		}
	}

	return exprs
}

// Unshown returns each message in the code of a module that no capture shows, by file and line. root is the module's
// directory, and its code must compile.
//
// A message is a string that holds a letter, and that the code passes to a function that shows text. Examples are
// fmt.Errorf, errors.New, http.Error, panic, those that print in fmt, log and testing, and those of flag that take a
// usage. The string may pass through functions and fields of the module first. So "no order %d" is a message here:
//
//	func fail(format string, args ...any) error { return fmt.Errorf("shop: "+format, args...) }
//
//	return fail("no order %d", id)
//
// A capture shows a message if one of its states has the message's text, with anything in place of a verb such as %d.
// Line breaks and other white space may differ.
//
// Unshown reads no test file. It also leaves out the messages in generated files, and those marked with [Internal].
func Unshown(root string) ([]Literal, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}

	pkgs, err := loadModule(root)
	if err != nil {
		return nil, err
	}

	shown := findShownVars(pkgs)
	states, err := capturedStates(root)
	if err != nil {
		return nil, err
	}

	var unshown []Literal
	for _, p := range pkgs {
		for _, l := range p.literals(shown) {
			if rel, err := filepath.Rel(root, l.Path); err == nil {
				l.Path = filepath.ToSlash(rel)
			}

			if !slices.ContainsFunc(states, l.heldBy) {
				unshown = append(unshown, l)
			}
		}
	}

	slices.SortFunc(unshown, func(a, b Literal) int { return cmp.Or(strings.Compare(a.Path, b.Path), a.Line-b.Line) })
	return unshown, nil
}

func capturedStates(root string) ([]string, error) {
	captures, err := Captures(root)
	if err != nil {
		return nil, err
	}

	var states []string
	for _, path := range captures {
		src, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}

		textOf := map[string]string{}
		for _, l := range captureLines(string(src)) {
			textOf[l.state] += l.text + "\n"
		}

		for _, text := range textOf {
			states = append(states, singleSpaced(text))
		}
	}

	return states, nil
}

// fieldKey returns "example.com/shop.Order.Note" for the field Note of the type Order.
func fieldKey(obj types.Object) string {
	field, ok := obj.(*types.Var)
	if !ok || !field.IsField() {
		return ""
	}

	scope := field.Pkg().Scope()
	for _, name := range scope.Names() {
		if t, ok := scope.Lookup(name).(*types.TypeName); ok && hasField(t, field.Origin()) {
			return field.Pkg().Path() + "." + name + "." + field.Name()
		}
	}

	// The struct type has no name, or a function declares it.
	return field.Pkg().Path() + "." + field.Name()
}

func findShownVars(pkgs []typedPackage) shownVars {
	shown := shownVars{params: map[paramKey]bool{}, fields: map[string]bool{}}

	// Once fail is known to show its parameter, a function that passes its own parameter to fail shows it too.
	// So look again until a round finds nothing new.
	for added := true; added; {
		added = false
		for _, p := range pkgs {
			added = p.addShownVars(shown) || added
		}
	}

	return shown
}

func hasField(t *types.TypeName, field *types.Var) bool {
	st, ok := t.Type().Underlying().(*types.Struct)
	return ok && slices.Contains(slices.Collect(st.Fields()), field)
}

func internalLines(src string) map[int]bool {
	lines := map[int]bool{}
	for i, line := range strings.Split(src, "\n") {
		number := i + 1
		code, found := strings.CutSuffix(strings.TrimSpace(line), Internal)
		switch {
		case found && code == "":
			lines[number+1] = true
		case found:
			lines[number] = true
		}
	}

	return lines
}

func loadModule(root string) ([]typedPackage, error) {
	// -export compiles each package, so the types of an import come from a file and not from its source.
	cmd := gocmd.Command(root, "list", "-e", "-export", "-deps",
		"-json=ImportPath,Dir,Export,GoFiles,CgoFiles,DepOnly", "./...")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w\n%s", err, stderr.String())
	}

	var listed []listedPackage
	exports := map[string]string{}
	for dec := json.NewDecoder(bytes.NewReader(out)); dec.More(); {
		var p listedPackage
		if err := dec.Decode(&p); err != nil {
			return nil, err
		}

		listed = append(listed, p)
		exports[p.ImportPath] = p.Export
	}

	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) { return os.Open(exports[path]) })
	var pkgs []typedPackage
	for _, p := range listed {
		if p.DepOnly {
			continue
		}

		typed, err := typeCheck(fset, imp, p)
		if err != nil {
			return nil, err
		}

		pkgs = append(pkgs, typed)
	}

	return pkgs, nil
}

func namedFuncLit(n ast.Node) (*ast.Ident, *ast.FuncLit) {
	var target, value ast.Expr
	switch n := n.(type) {
	case *ast.AssignStmt:
		if len(n.Lhs) == 1 && len(n.Rhs) == 1 {
			target, value = n.Lhs[0], n.Rhs[0]
		}
	case *ast.ValueSpec:
		if len(n.Names) == 1 && len(n.Values) == 1 {
			target, value = n.Names[0], n.Values[0]
		}
	}

	name, isName := target.(*ast.Ident)
	lit, isFunc := value.(*ast.FuncLit)
	if !isName || !isFunc {
		return nil, nil
	}

	return name, lit
}

// operands returns a, b and c for a + b + c.
func operands(e ast.Expr) []ast.Expr {
	if b, ok := ast.Unparen(e).(*ast.BinaryExpr); ok && b.Op == token.ADD {
		return append(operands(b.X), operands(b.Y)...)
	}

	return []ast.Expr{e}
}

func showsText(fn types.Object, param *types.Var) bool {
	// The method Error of the type error has no package.
	if _, ok := fn.(*types.Func); !ok || fn.Pkg() == nil {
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

// singleSpaced lets a message match a capture in which the program wrapped the message over two lines.
func singleSpaced(s string) string { return strings.Join(strings.Fields(s), " ") }

func typeCheck(fset *token.FileSet, imp types.Importer, p listedPackage) (typedPackage, error) {
	typed := typedPackage{fset: fset, info: &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
		Uses: map[*ast.Ident]types.Object{},
	}}
	for _, name := range slices.Concat(p.GoFiles, p.CgoFiles) {
		f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, parser.ParseComments)
		if err != nil {
			return typed, err
		}

		typed.files = append(typed.files, f)
	}

	var err error
	conf := types.Config{Importer: imp, FakeImportC: true}
	typed.types, err = conf.Check(p.ImportPath, fset, typed.files, typed.info)
	return typed, err
}
