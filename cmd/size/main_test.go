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

// TestCommand runs go tool size as its user does, and saves what each run shows.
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

	claim.Must(t, os.Symlink("dev@laptop.4242", filepath.Join(dir, ".#shop.go")))
	claim.Must(t, os.Symlink("dev@laptop.4242", filepath.Join(dir, "order", ".#order.go")))

	one := exec.Command(bin, "order")
	one.Dir = dir
	out, err := one.CombinedOutput()
	claim.Must(t, err)
	capture.Text(t, "one directory", "$ go tool size order\n"+string(out))
	if bytes.HasSuffix(out, []byte("\n\n")) {
		t.Errorf("size order wrote %q; want no blank line at the end", out)
	}

	three := exec.Command(bin, "order", "docs", ".")
	three.Dir = dir
	out, err = three.CombinedOutput()
	claim.Must(t, err)
	capture.Text(t, "three directories, two with an Emacs lock file", "$ go tool size order docs .\n"+string(out))

	missing := exec.Command(bin, "ordr")
	missing.Dir = dir
	out, _ = missing.CombinedOutput()
	capture.Text(t, "a directory that does not exist", "$ go tool size ordr\n"+string(out))

	claim.Must(t, os.WriteFile(filepath.Join(dir, "docs", "docs.go"), []byte("package docs\n\nvar s = \"a\n"), 0o644))
	unclosed := exec.Command(bin, ".")
	unclosed.Dir = dir
	out, _ = unclosed.CombinedOutput()
	capture.Text(t, "a file with an unclosed string", "$ go tool size .\n"+string(out))

	split := exec.Command(bin, "-languages", "order")
	split.Dir = dir
	out, err = split.CombinedOutput()
	claim.Must(t, err)
	capture.Text(t, "the code lines by language", "$ go tool size -languages order\n"+string(out))

	both := exec.Command(bin, "-comments", "-languages")
	out, _ = both.CombinedOutput()
	capture.Text(t, "two flags that exclude each other", "$ go tool size -comments -languages\n"+string(out))
	if code := both.ProcessState.ExitCode(); code != 2 {
		t.Errorf("size -comments -languages exits %d; want 2", code)
	}

	claim.Must(t, os.Mkdir(filepath.Join(dir, "order", ".git"), 0o755))
	noGit := exec.Command(bin, "order")
	noGit.Dir = dir
	noGit.Env = append(os.Environ(), "PATH=")
	out, err = noGit.CombinedOutput()
	claim.Must(t, err)
	capture.Text(t, "a repository on a machine with no git", "$ go tool size order\n"+string(out))

	help, _ := exec.Command(bin, "-h").CombinedOutput()
	capture.Text(t, "the help", "$ go tool size -h\n"+string(help))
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
			if got := countSource(t, tt.path, tt.src).byKind; got != tt.want {
				t.Errorf("countFile().byKind = %v; want %v", got, tt.want)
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
			got := countSource(t, "p/p.go", src)
			sum := 0
			for _, n := range got.byKind {
				sum += n
			}

			if sum != got.comment {
				t.Errorf("byKind = %v, which adds up to %d; want %d, the comment lines", got.byKind, sum, got.comment)
			}
		})
	}
}

// TestFileExample checks that each line of code or comment in an example_test.go file counts as comment. By kind,
// each counts as example.
func TestFileExample(t *testing.T) {
	src := "package p_test\n\n// Example shows p.\nfunc Example() {\n\t// Output:\n}\n"
	got := countSource(t, "p/example_test.go", src)
	if want := (count{comment: 5, byKind: [numKinds]int{example: 5}}); got != want {
		t.Errorf("countFile() = %+v; want %+v", got, want)
	}
}

// TestFileGenerated holds that each line of a generated file counts as generated, in a test file too.
func TestFileGenerated(t *testing.T) {
	src := "// Code generated by sqlc. DO NOT EDIT.\n\npackage db\n\n// Q is a query.\nvar Q = 1\n"
	got := countSource(t, "p/query_test.go", src)
	if want := (count{generated: 4}); got != want {
		t.Errorf("countFile() = %+v; want %+v", got, want)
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

	got, err := countFile("shop.go")
	claim.Must(t, err)

	if want := (count{test: 2, comment: 1, byKind: [numKinds]int{helper: 1}}); got != want {
		t.Errorf("countFile() = %+v; want %+v", got, want)
	}
}

// TestLineDirective checks that a //line comment moves no line's count. token.File's Line reports such a line under
// the number that the comment gives, which is past the file's last line here.
func TestLineDirective(t *testing.T) {
	src := "package p\n\n//line p.y:9000\nvar a = 1\n\n// b is two.\nvar b = 2\n"
	got := countSource(t, "p/p.go", src)
	want := count{code: 3, comment: 2, byKind: [numKinds]int{unexportedDoc: 1, other: 1}}
	if got != want {
		t.Errorf("countFile() = %+v; want %+v", got, want)
	}
}

func TestLines(t *testing.T) {
	src := "// Package p\npackage p\n\n/*\nblock\n*/\nvar s = `raw\n\nstring` // trailing\n\n\t// indented\nfunc f() {}"
	got := countSource(t, "p/p.go", src)
	want := count{code: 5, comment: 5, byKind: [numKinds]int{packageDoc: 1, unexportedDoc: 4}}
	if got != want {
		t.Errorf("countFile() = %+v; want %+v", got, want)
	}
}

// TestReport checks the three tables that report writes for the same rows. A row with no name is a blank line.
func TestReport(t *testing.T) {
	rows := []row{
		{"order", count{code: 15, test: 13, comment: 3, byKind: [numKinds]int{packageDoc: 1, exportedDoc: 2},
			byLanguage: [numLanguages]int{golang: 15}}},
		{},
		{"total", count{code: 15, test: 25, comment: 4, byKind: [numKinds]int{packageDoc: 1, exportedDoc: 2, helper: 1},
			byLanguage: [numLanguages]int{golang: 15}}},
	}
	for _, tt := range []struct {
		name  string
		table table
		want  string
	}{
		{"the usual table", usual, "" +
			"        code   fake   test  bench  generated  comment  test%  comment%\n" +
			"order     15      0     13      0          0        3    86%       10%\n" +
			"\n" +
			"total     15      0     25      0          0        4   166%       10%\n"},
		{"the -comments table", byComment, "" +
			"       package  exported  unexported  field  inline  other   test  helper  example  non-go\n" +
			"order        1         2           0      0       0      0      0       0        0       0\n" +
			"\n" +
			"total        1         2           0      0       0      0      0       1        0       0\n"},
		{"the -languages table", byLanguage, "" +
			"          go     js     ts   html    css    sql  templ\n" +
			"order     15      0      0      0      0      0      0\n" +
			"\n" +
			"total     15      0      0      0      0      0      0\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var b bytes.Buffer
			report(&b, rows, tt.table)
			if got := b.String(); got != tt.want {
				t.Errorf("report wrote:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

// TestTally checks what counts in a git repository, where no table's sample shows it.
func TestTally(t *testing.T) {
	dir := t.TempDir()
	write := func(path string) {
		path = filepath.Join(dir, path)
		claim.Must(t, os.MkdirAll(filepath.Dir(path), 0o755))
		claim.Must(t, os.WriteFile(path, []byte("a {}\n"), 0o644))
	}

	run := func(args ...string) {
		_, err := git(dir, args...)
		claim.Must(t, err)
	}

	// A git hook that runs this test sets these for its own repository.
	t.Setenv("GIT_DIR", filepath.Join(dir, "none"))
	t.Setenv("GIT_INDEX_FILE", filepath.Join(dir, "none"))
	run("init")
	claim.Must(t, os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("bin/\n"), 0o644))
	write("web/site.css")
	write("bin/kept.css")
	run("add", "--force", "bin/kept.css")
	write("bin/lib/out.css")
	run("init", "repos/shop")
	claim.Must(t, os.WriteFile(filepath.Join(dir, "repos", "shop", ".gitignore"), []byte("*\n!a.css\n"), 0o644))
	write("repos/shop/a.css")
	write("repos/shop/dist/out.css")
	claim.Must(t, os.Symlink("site.css", filepath.Join(dir, "web", "link.css")))
	claim.Must(t, os.Symlink("gone.css", filepath.Join(dir, "web", "broken.css")))
	claim.Must(t, os.Symlink("../bin", filepath.Join(dir, "web", "dir.css")))

	for _, tt := range []struct {
		name, root string
		want       int
	}{
		{"a symbolic link counts as nothing", "web", 1},
		{"a tracked file counts, though git ignores its directory", ".", 3},
		{"an ignored directory counts when size is given it", "bin/lib", 1},
		{"an ignored directory with a tracked file counts whole", "bin", 2},
		{"a repository below the directory has ignored files of its own", "repos", 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, got, err := tally(filepath.Join(dir, tt.root))
			claim.Must(t, err)
			if got.code != tt.want {
				t.Errorf("tally(%s) counts %d lines of code; want %d", tt.root, got.code, tt.want)
			}
		})
	}
}

// countSource writes src to path in a new directory, and counts it there.
func countSource(t *testing.T, path, src string) count {
	t.Helper()
	path = filepath.Join(t.TempDir(), path)
	claim.Must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	claim.Must(t, os.WriteFile(path, []byte(src), 0o644))
	c, err := countFile(path)
	claim.Must(t, err)

	return c
}
