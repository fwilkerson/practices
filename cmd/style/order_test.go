package main

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/capture"
	"github.com/fwilkerson/practices/claim"
	"github.com/fwilkerson/practices/internal/style"
)

// TestOrder runs go tool style on files that are out of order. Package style's own tests hold the order itself.
func TestOrder(t *testing.T) {
	const (
		unsorted    = "package cart\n\nfunc parse() {}\n\nfunc Checkout() {}\n"
		sorted      = "package cart\n\nfunc Checkout() {}\n\nfunc parse() {}\n"
		loneComment = "package cart\n\nfunc parse() {}\n\n// Helpers.\n\nfunc Checkout() {}\n"
	)
	bin := build(t)
	for _, tc := range []struct {
		state     string
		args      []string
		src, want string
		fails     bool
	}{
		{"a list of a file out of order", []string{"-l", "."}, unsorted, unsorted, true},
		{"a fix of a file out of order", []string{"."}, unsorted, sorted, false},
		{"a comment that stands alone", []string{"."}, loneComment, loneComment, true},
	} {
		path := filepath.Join(t.TempDir(), "cart.go")
		claim.Must(t, os.WriteFile(path, []byte(tc.src), 0o644))
		shown, err := run(bin, filepath.Dir(path), tc.args...)
		capture.Text(t, tc.state, shown)

		got, readErr := os.ReadFile(path)
		claim.Must(t, readErr)
		if failed := err != nil; failed != tc.fails || string(got) != tc.want {
			t.Errorf("%s: style returned %v and left\n%s\nwant failure = %t and\n%s",
				tc.state, err, got, tc.fails, tc.want)
		}
	}
}

// TestOrderRunsTheSame fixes a program that prints another line if its variables or its init functions trade places.
func TestOrderRunsTheSame(t *testing.T) {
	const src = `package main

import "fmt"

func next() int { count++; return count }

func main() { fmt.Println(zebra, apple, trace) }

func init() { trace += "first " }

var count int

func init() { trace += "second " }

var zebra = next()

var trace string

var apple = next()
`
	path := filepath.Join(t.TempDir(), "main.go")
	claim.Must(t, os.WriteFile(path, []byte(src), 0o644))
	before, err := exec.Command("go", "run", path).CombinedOutput()
	claim.Must(t, err)

	_, err = run(build(t), filepath.Dir(path), ".")
	claim.Must(t, err)
	fixed, err := os.ReadFile(path)
	claim.Must(t, err)
	after, err := exec.Command("go", "run", path).CombinedOutput()
	claim.Must(t, err)

	if !claim.Holds(string(before) == "1 2 first second \n", string(after) == string(before), string(fixed) != src) {
		t.Errorf("the program printed %q, then %q once style left\n%s", before, after, fixed)
	}
}

// TestOrderThisModule reverses the functions of each file in a copy of this module. style must then leave a module
// that holds the same declarations and passes its own tests.
func TestOrderThisModule(t *testing.T) {
	dir := t.TempDir()
	copyModule(t, dir)
	before := map[string][]string{}
	claim.Must(t, style.Walk(dir, func(path string, src []byte) error {
		before[path] = declarations(t, src)
		return os.WriteFile(path, reversed(t, src), 0o644)
	}))

	if out, err := run(build(t), dir, "."); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	after := map[string][]string{}
	claim.Must(t, style.Walk(dir, func(path string, src []byte) error {
		after[path] = declarations(t, src)
		return nil
	}))

	if !maps.EqualFunc(before, after, slices.Equal) {
		t.Errorf("the declarations differ (-before +after):\n%s", claim.Diff(before, after))
	}

	// The copy's tests leave out this one, which would copy the copy.
	for _, args := range [][]string{{"vet", "./..."}, {"test", "-skip", "^TestOrderThisModule$", "./..."}} {
		cmd := exec.Command("go", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("go %s: %v\n%s", args[0], err, out)
		}
	}
}

// copyModule copies this module to dir, without .git. go test runs a test again when a directory that the test listed
// changes, and each git command changes the time of .git. So ls lists the root, which go test does not see.
func copyModule(t *testing.T, dir string) {
	t.Helper()
	root := filepath.Join("..", "..")
	names, err := exec.Command("ls", "-A", root).Output()
	claim.Must(t, err)
	for name := range strings.FieldsSeq(string(names)) {
		if name == ".git" {
			continue
		}

		from, to := filepath.Join(root, name), filepath.Join(dir, name)
		info, err := os.Stat(from)
		claim.Must(t, err)
		if info.IsDir() {
			claim.Must(t, os.CopyFS(to, os.DirFS(from)))
			continue
		}

		src, err := os.ReadFile(from)
		claim.Must(t, err, os.WriteFile(to, src, 0o644))
	}
}

// declarations returns the text of each declaration in src with its comments, sorted.
func declarations(t *testing.T, src []byte) []string {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	claim.Must(t, err)

	var all []string
	for _, d := range f.Decls {
		var text bytes.Buffer
		claim.Must(t, format.Node(&text, fset, &printer.CommentedNode{Node: d, Comments: f.Comments}))
		all = append(all, text.String())
	}

	slices.Sort(all)
	return all
}

// reversed returns src with its functions in reverse, each with its doc. The init functions stay, as Go runs them in
// the order they are written.
func reversed(t *testing.T, src []byte) []byte {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	claim.Must(t, err)

	offset := fset.File(f.FileStart).Offset
	var starts, ends []int
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name != "init" {
			start := fn.Pos()
			if fn.Doc != nil {
				start = fn.Doc.Pos()
			}

			starts, ends = append(starts, offset(start)), append(ends, offset(fn.End()))
		}
	}

	var out []byte
	last := 0
	for i, start := range starts {
		j := len(starts) - 1 - i
		out = append(out, src[last:start]...)
		out = append(out, src[starts[j]:ends[j]]...)
		last = ends[i]
	}

	return append(out, src[last:]...)
}
