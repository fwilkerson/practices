// Package acceptance_test runs go tool size as its user does, for each acceptance test of the spec size-languages.
package acceptance_test

import (
	"bytes"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/claim"
	"github.com/fwilkerson/practices/internal/style"
)

// bin is the path of the command that TestMain builds.
var bin string

// each holds a file of each language but templ. Each has a count of code lines of its own, from 1 to 6.
var each = files{
	"a.go":   "// Package a is a sample.\npackage a\n",
	"a.js":   "// one\n// two\na()\nb()\n",
	"a.ts":   "/* one */\na()\nb()\nc()\n",
	"a.html": "<!-- one -->\n<p>\na\n</p>\n<hr>\n",
	"a.css":  "/* one\ntwo */\na {\nb: c;\nd: e;\nf: g;\n}\n",
	"a.sql":  "-- one\nSELECT\na,\nb,\nc\nFROM\nd;\n",
}

// files holds the text of each file, by its path.
type files map[string]string

// A table holds the cells of each row by their headings, by the name of the row.
type table map[string]map[string]string

func TestAT10UnclosedComment(t *testing.T) {
	got := size(t, write(t, files{"a.go": "package a\n", "a.css": "a {}\n/* b\n\nc {}\n"}))
	got.holds(t, ".", map[string]int{"code": 2, "comment": 3})
}

func TestAT11TestDirectories(t *testing.T) {
	dir := write(t, files{
		"app.ts":                  "a()\n",
		"tests/browser/helper.ts": "a()\nb()\n",
		"e2e/helpers/seed.ts":     "a()\nb()\nc()\n",
	})
	gitInit(t, dir)
	size(t, dir).holds(t, ".", map[string]int{"code": 1, "test": 5})
	size(t, filepath.Join(dir, "tests", "browser")).holds(t, ".", map[string]int{"code": 0, "test": 2})
}

func TestAT12TemplateComment(t *testing.T) {
	got := size(t, write(t, files{"page.html": "<p>\n{{/* a\n\nb */}}\n</p>\n"}))
	got.holds(t, ".", map[string]int{"code": 2, "comment": 3})
}

func TestAT13GitIgnored(t *testing.T) {
	dir := write(t, files{
		".gitignore":   "build/\n",
		"app.js":       "a()\n",
		"main.go":      "package main\n",
		"build/out.js": "a()\n",
		"build/out.go": "package build\n",
	})
	gitInit(t, dir)
	got := size(t, dir)
	got.holds(t, ".", map[string]int{"code": 2})
	got.lacks(t, "build")
}

func TestAT14Templ(t *testing.T) {
	dir := write(t, files{"page.templ": "// a\npackage page\n\n// b\ntempl Page() {\n<p>c</p>\n}\n"})
	size(t, dir).holds(t, ".", map[string]int{"code": 4, "comment": 2})
	size(t, dir, "-languages").holds(t, ".", map[string]int{"templ": 4})
}

func TestAT1EachLanguageCounts(t *testing.T) {
	got := size(t, write(t, each))
	got.holds(t, ".", map[string]int{"code": 1 + 2 + 3 + 4 + 5 + 6, "comment": 1 + 2 + 1 + 1 + 2 + 1})
}

func TestAT2LanguagesSplitsCode(t *testing.T) {
	inWeb := files{}
	for path, text := range each {
		inWeb["web/"+path] = text
	}

	dir := write(t, inWeb)
	want := map[string]int{"go": 1, "js": 2, "ts": 3, "html": 4, "css": 5, "sql": 6}
	split := size(t, dir, "-languages")
	split.holds(t, "web", want)
	size(t, dir).holds(t, "web", map[string]int{"code": split.sum(t, "web")})
}

func TestAT3MarkersInStringsAndBlankLines(t *testing.T) {
	dir := write(t, files{
		"js/a.js":   "a = '/* b'\n/* c\n\nd */\ne() // f\n\ng()\n",
		"css/a.css": "a { b: '/* c' }\n/* d\n\ne */\nf {} /* g */\n\nh {}\n",
		"sql/a.sql": "SELECT '-- a /* b';\n/* c\n\nd */\nSELECT 1; -- e\n\nSELECT 2;\n",
	})
	got := size(t, dir)
	for _, row := range []string{"js", "css", "sql"} {
		got.holds(t, row, map[string]int{"code": 3, "comment": 3})
	}
}

func TestAT4TestFiles(t *testing.T) {
	got := size(t, write(t, files{"cart.ts": "a()\n", "cart.test.ts": "a()\nb()\n", "cart.spec.js": "a()\nb()\nc()\n"}))
	got.holds(t, ".", map[string]int{"code": 1, "test": 5})
}

func TestAT5MinifiedFiles(t *testing.T) {
	got := size(t, write(t, files{
		"site.js":     "// a\nb()\n",
		"lib.min.js":  "/* a */\n\nb()\n",
		"lib.min.css": "/* a\n\nb */\nc{}\n",
	}))
	got.holds(t, ".", map[string]int{"generated": 5, "code": 1, "comment": 1})
}

func TestAT6NodeModules(t *testing.T) {
	got := size(t, write(t, files{"app.js": "a()\n", "node_modules/lib/index.js": "a()\nb()\n"}))
	got.holds(t, ".", map[string]int{"code": 1})
	got.lacks(t, "node_modules")
}

func TestAT7ScriptAndStyle(t *testing.T) {
	dir := write(t, files{"page.html": "<!-- a -->\n<style>\n/* b */\nc {}\nd {}\n</style>\n" +
		"<script>\n// e\nf()\ng()\nh()\n</script>\n<p>\n"})
	size(t, dir, "-languages").holds(t, ".", map[string]int{"css": 2, "js": 3, "html": 5})
	size(t, dir).holds(t, ".", map[string]int{"comment": 3})
}

func TestAT8CommentsAddUp(t *testing.T) {
	dir := write(t, files{"a.go": "// Package a is a sample.\npackage a\n", "a.ts": "// a\n/* b\nc */\nd()\n"})
	split := size(t, dir, "-comments")
	split.holds(t, ".", map[string]int{"package": 1, "non-go": 3})
	size(t, dir).holds(t, ".", map[string]int{"comment": split.sum(t, ".")})
}

func TestAT9OwnFiles(t *testing.T) {
	got := size(t, write(t, files{"main.go": "package main\n", "app.ts": "a()\nb()\n", "web/a.css": "a {}\n"}))
	got.holds(t, "*", map[string]int{"code": 3})
	for name := range got {
		if strings.HasSuffix(name, ".go") {
			t.Errorf("a row is named %s; want no name that ends in .go", name)
		}
	}
}

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "size")
	if err != nil {
		log.Fatal(err)
	}

	bin = filepath.Join(dir, "size")
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/size").CombinedOutput(); err != nil {
		log.Fatalf("go build: %v\n%s", err, out)
	}

	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// holds fails t where a cell of the row differs from want, which names each cell by its heading.
func (got table) holds(t *testing.T, row string, want map[string]int) {
	t.Helper()
	for head, n := range want {
		if cell := got[row][head]; cell != strconv.Itoa(n) {
			t.Errorf("row %s has %q under %s; want %d", row, cell, head, n)
		}
	}
}

func (got table) lacks(t *testing.T, row string) {
	t.Helper()
	if _, ok := got[row]; ok {
		t.Errorf("size prints a row for %s; want none", row)
	}
}

func (got table) sum(t *testing.T, row string) int {
	t.Helper()
	sum := 0
	for _, cell := range got[row] {
		n, err := strconv.Atoi(cell)
		claim.Must(t, err)
		sum += n
	}

	return sum
}

// gitInit makes dir a repository. It drops the variables that a git hook sets for the repository it runs in.
func gitInit(t *testing.T, dir string) {
	t.Helper()
	cmd := exec.Command("git", "init", dir)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(variable string) bool {
		return strings.HasPrefix(variable, "GIT_")
	})

	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
}

// size runs go tool size in dir, and reads the table it prints.
func size(t *testing.T, dir string, args ...string) table {
	t.Helper()
	// go test caches a pass until a file that the test itself read changes. It does not see what go build reads.
	for _, path := range style.Files("../../cmd/size", "*.go") {
		_, err := os.ReadFile(path)
		claim.Must(t, err)
	}

	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("size %v: %v\n%s", args, err, &stderr)
	}

	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	heads := strings.Fields(lines[0])
	got := table{}
	for _, line := range lines[1:] {
		cells := strings.Fields(line)
		if len(cells) != len(heads)+1 {
			t.Fatalf("size %v printed the row %q; want a name and %d cells", args, line, len(heads))
		}

		got[cells[0]] = map[string]string{}
		for i, head := range heads {
			got[cells[0]][head] = cells[i+1]
		}
	}

	return got
}

// write writes each file in a new directory, and returns the directory.
func write(t *testing.T, fs files) string {
	t.Helper()
	dir := t.TempDir()
	for path, text := range fs {
		path = filepath.Join(dir, path)
		claim.Must(t, os.MkdirAll(filepath.Dir(path), 0o755))
		claim.Must(t, os.WriteFile(path, []byte(text), 0o644))
	}

	return dir
}
