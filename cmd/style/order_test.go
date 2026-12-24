package main

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"testing"

	"github.com/fwilkerson/practices/capture"
	"github.com/fwilkerson/practices/claim"
	"github.com/fwilkerson/practices/internal/style"
)

// checkout is the file system of a directory, without its .git. go test runs a test again when an entry of a directory
// that the test listed changes, and each git command changes .git. So ReadDir opens the directory itself by syscall,
// which go test does not see. go test sees the call of Stat, and an entry added to the directory changes its time.
type checkout struct {
	fs.FS
	dir string
}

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
	root := filepath.Join("..", "..")
	claim.Must(t, os.CopyFS(dir, checkout{os.DirFS(root), root}))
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

func (c checkout) Lstat(name string) (fs.FileInfo, error) { return fs.Lstat(c.FS, name) }

func (c checkout) ReadDir(name string) ([]fs.DirEntry, error) {
	if name != "." {
		return fs.ReadDir(c.FS, name)
	}

	fd, err := syscall.Open(c.dir, syscall.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}

	dir := os.NewFile(uintptr(fd), c.dir)
	defer dir.Close()
	entries, err := dir.ReadDir(-1)
	return slices.DeleteFunc(entries, func(e fs.DirEntry) bool { return e.Name() == ".git" }), err
}

func (c checkout) ReadLink(name string) (string, error) { return fs.ReadLink(c.FS, name) }

func (c checkout) Stat(name string) (fs.FileInfo, error) { return fs.Stat(c.FS, name) }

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
