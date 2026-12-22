package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/capture"
	"github.com/fwilkerson/practices/claim"
)

// code is a file that holds a comment of each kind that a file of code counts.
const code = `// Package p is a sample.
package p

// These imports serve M.
import "fmt"

// A is exported, though b is not.
const (
	A = 1
	b = 2 // A comment after code is no comment line.
)

// t is unexported.
type t struct {
	// F is a field.
	F int
}

// This comment stands alone.

// M has an exported name.
func (t) M() {
	// This comment is inline.
	fmt.Println(func() int {
		// A func literal's body is a body too.
		return A + b
	})
}

// Test has a test's name.
func Test() {}
`

// tests is a test file's source. Three of its funcs are named as go test names a test, a benchmark and an example.
const tests = `// Package p_test tests p.
package p_test

// TestTotal checks a total.
// Its doc has two lines.
func TestTotal(t *testing.T) {
	// A comment inside a test is a helper's line.
}

// Testify is a helper, since a lowercase letter follows Test.
func Testify() {}

// TestMethod is a method, which go test never runs.
func (s suite) TestMethod() {}

// BenchmarkTotal counts as a test.
func BenchmarkTotal(b *testing.B) {}

// Example counts as one too.
func Example() {}
`

// TestCommand runs go tool size as its user does, on two directories, then asks for its flags.
func TestCommand(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "size")
	built, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, built)
	}

	dir := t.TempDir()
	claim.Must(t, os.MkdirAll(filepath.Join(dir, "docs"), 0o755))
	claim.Must(t, os.MkdirAll(filepath.Join(dir, "order"), 0o755))
	claim.Must(t, os.WriteFile(filepath.Join(dir, "order", "order.go"), []byte(code), 0o644))

	two := exec.Command(bin, "order", "docs")
	two.Dir = dir
	out, err := two.CombinedOutput()
	claim.Must(t, err)
	capture.Text(t, "two directories", "$ go tool size order docs\n"+string(out))

	flags, _ := exec.Command(bin, "-h").CombinedOutput()
	capture.Text(t, "a list of the flags", "$ go tool size -h\n"+strings.ReplaceAll(string(flags), bin, "size"))
}

// TestCommentKinds checks the column that each comment line counts in, by the kind of file and of comment.
func TestCommentKinds(t *testing.T) {
	for _, tt := range []struct {
		name, path, src string
		want            [numKinds]int
	}{
		{"a file of code", "p/p.go", code,
			[numKinds]int{packageDoc: 1, exportedDoc: 3, unexportedDoc: 1, fieldDoc: 1, inline: 2, other: 2}},
		{"a test file", "p/p_test.go", tests, [numKinds]int{testDoc: 4, helper: 4}},
		{"a file of a directory named ptest", "ptest/p.go", code, [numKinds]int{helper: 10}},
		{"a benchmark file", "p/p_bench_test.go", tests, [numKinds]int{testDoc: 4, helper: 4}},
		{"a directive", "p/p.go", "package p\n\n// Data holds the file.\n//\n//go:embed p.go\nvar Data string\n\n" +
			"//go:generate stringer -type=K\n\n//nolint:gocyclo\nfunc f() {}\n\n//go:noinline\nfunc G() {}\n",
			[numKinds]int{exportedDoc: 2, other: 4}},
		{"a directive in a test file", "p/p_test.go", "package p\n\n//go:noinline\nfunc TestA(t *testing.T) {}\n",
			[numKinds]int{helper: 1}},
		{"block comments with CRLF line ends", "p/p.go", "/*\r\nPackage p is a sample.\r\nIt has three lines.\r\n" +
			"And a fourth.\r\n*/\r\npackage p\r\n\r\n/*\r\nF is exported.\r\nMore.\r\n*/\r\nfunc F() {}\r\n",
			[numKinds]int{packageDoc: 5, exportedDoc: 4}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := commentKinds(tt.path, []byte(tt.src))
			if err != nil || got != tt.want {
				t.Errorf("commentKinds = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

// TestCommentKindsAddUp checks that the kinds of a file add up to its comment lines. The file may fail to parse, with
// one error, or with more than the 10 that the parser reports before it stops.
func TestCommentKindsAddUp(t *testing.T) {
	for name, src := range map[string]string{
		"a file of code":       code,
		"a test file":          tests,
		"a //line comment":     "package p\n\n//line p.y:9000\n// a is one.\nvar a = 1\n",
		"a block comment":      "package p\n\n/*\nb is two.\n*/\nvar b = 2 /* and\nmore */\n",
		"one syntax error":     "package p\n\n// A is one.\nvar A =\n\n// b is two.\nfunc b() {}\n",
		"twenty syntax errors": "package p\n" + strings.Repeat("\n// c is three.\nfunc {\n", 20),
		"no package clause":    "// d is four.\nvar d = 4\n",
	} {
		t.Run(name, func(t *testing.T) {
			all, errLines := lines([]byte(src))
			byKind, err := commentKinds("p/p.go", []byte(src))
			claim.Must(t, errLines, err)

			sum := 0
			for _, n := range byKind {
				sum += n
			}

			if sum != all.comment {
				t.Errorf("commentKinds = %v, which add up to %d; want %d, the comment lines", byKind, sum, all.comment)
			}
		})
	}
}

// TestFileExample checks that each line of code or comment in an example_test.go file counts as comment. By kind,
// each counts as example.
func TestFileExample(t *testing.T) {
	path := filepath.Join(t.TempDir(), "example_test.go")
	src := "package p_test\n\n// Example shows p.\nfunc Example() {\n\t// Output:\n}\n"
	claim.Must(t, os.WriteFile(path, []byte(src), 0o644))

	got, err := file(path)
	claim.Must(t, err)

	if want := (count{comment: 5, byKind: [numKinds]int{example: 5}}); got != want {
		t.Errorf("file() = %+v; want %+v", got, want)
	}
}

// TestFileGenerated holds that each line of a generated file counts as generated, in a test file too.
func TestFileGenerated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "query_test.go")
	src := "// Code generated by sqlc. DO NOT EDIT.\n\npackage db\n\n// Q is a query.\nvar Q = 1\n"
	claim.Must(t, os.WriteFile(path, []byte(src), 0o644))

	got, err := file(path)
	claim.Must(t, err)

	if want := (count{generated: 4}); got != want {
		t.Errorf("file() = %+v; want %+v", got, want)
	}
}

// TestFileOfTheWorkingDirectory checks that a file counts as test when size runs inside its directory, whose name
// ends in test. The file's path then names no directory.
func TestFileOfTheWorkingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shoptest")
	claim.Must(t, os.Mkdir(dir, 0o755))
	src := "package shoptest\n\n// A is one.\nvar A = 1\n"
	claim.Must(t, os.WriteFile(filepath.Join(dir, "shop.go"), []byte(src), 0o644))
	t.Chdir(dir)

	got, err := file("shop.go")
	claim.Must(t, err)

	if want := (count{test: 2, comment: 1, byKind: [numKinds]int{helper: 1}}); got != want {
		t.Errorf("file() = %+v; want %+v", got, want)
	}
}

// TestLineDirective checks that a //line comment moves no line's count. token.File's Line reports such a line under
// the number that the comment gives, which is past the file's last line here.
func TestLineDirective(t *testing.T) {
	src := "package p\n\n//line p.y:9000\nvar a = 1\n\n// b is two.\nvar b = 2\n"
	got, err := lines([]byte(src))
	claim.Must(t, err)

	want := count{code: 3, comment: 2}
	if got != want {
		t.Errorf("lines() = %+v; want %+v", got, want)
	}
}

func TestLines(t *testing.T) {
	src := "// Package p\npackage p\n\n/*\nblock\n*/\nvar s = `raw\n\nstring` // trailing\n\n\t// indented\nfunc f() {}"
	got, err := lines([]byte(src))
	claim.Must(t, err)

	want := count{code: 5, comment: 5}
	if got != want {
		t.Errorf("lines() = %+v; want %+v", got, want)
	}
}

// TestReport checks the two tables that report writes for the same rows. A row with no name is a blank line.
func TestReport(t *testing.T) {
	rows := []row{
		{"order", count{code: 15, test: 13, comment: 3, byKind: [numKinds]int{packageDoc: 1, exportedDoc: 2}}},
		{},
		{"total", count{code: 15, test: 25, comment: 4, byKind: [numKinds]int{packageDoc: 1, exportedDoc: 2, helper: 1}}},
	}
	for _, tt := range []struct {
		name   string
		byKind bool
		want   string
	}{
		{"the usual table", false, "" +
			"        code   fake   test  bench  generated  comment  test%  comment%\n" +
			"order     15      0     13      0          0        3    86%       10%\n" +
			"\n" +
			"total     15      0     25      0          0        4   166%       10%\n"},
		{"the -comments table", true, "" +
			"       package  exported  unexported  field  inline  other   test  helper  example\n" +
			"order        1         2           0      0       0      0      0       0        0\n" +
			"\n" +
			"total        1         2           0      0       0      0      0       1        0\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var b bytes.Buffer
			report(&b, rows, tt.byKind)
			if got := b.String(); got != tt.want {
				t.Errorf("report wrote:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}
