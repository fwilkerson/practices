// Command size counts the lines of Go under each directory it is given, or the working directory:
//
//	$ go tool size .
//	        code   fake   test  bench  generated  comment  test%  comment%
//	docs       0      0      0      0          0        0      -         -
//	order     15      0     13      0          0        3    86%       10%
//	*.go       0      0     12      0          0        1      -        8%
//	.         15      0     25      0          0        4   166%       10%
//
// It prints a row for each subdirectory, a row for the directory's own files, and the directory's total. Given more
// than one directory, it adds a row for the total of all. Run it again on a large row to see inside it, such as
// go tool size order.
//
// It skips the directories that ./... skips: testdata, vendor, and each name that starts with . or _. It classifies
// each line as cloc does. A line with any code is code, and a line with only a comment is comment. Each line of code
// goes in one of five columns:
//
//   - generated counts the files that a program wrote, and their comment lines too. A line above the package clause
//     of such a file matches the pattern at https://go.dev/s/generatedcode.
//   - bench counts the files whose name ends in _bench_test.go, which hold the benchmarks.
//   - test counts the other _test.go files, and the files of a directory whose name ends in test, such as repotest.
//   - fake counts each fake.go, which stands in for an outside system when a program runs locally.
//   - code counts the rest.
//
// The comment column counts the comment lines of every other file. An example_test.go file is documentation,
// checked when the tests run, so its lines of code count as comment too.
//
// test% is test lines per 100 code lines. comment% is comment lines per 100 lines of code, fake, test and bench.
//
// With -comments, it prints the comment column alone, by what each line documents:
//
//	$ go tool size -comments .
//	       package  exported  unexported  field  inline  other   test  helper  example
//	docs         0         0           0      0       0      0      0       0        0
//	order        1         2           0      0       0      0      0       0        0
//	*.go         0         0           0      0       0      0      0       1        0
//	.            1         2           0      0       0      0      0       1        0
//
// Each row adds up to its comment column. The first six columns count the files of the code and fake columns:
//
//   - package counts each package doc.
//   - exported and unexported count the doc of a func, a type, a variable or a constant, by its name. The doc of a
//     group counts as exported when one of the group's names is.
//   - field counts the doc of a struct's field, or of an interface's method.
//   - inline counts each comment inside a func's body.
//   - other counts the rest, such as a comment that stands between two declarations, or a directive like //go:embed.
//
// test and helper count the files of the test and bench columns. In a _test.go file, test counts the doc of each func
// named Test, Benchmark, Fuzz or Example, as go test names them. helper counts every other comment line. example
// counts each line of code or comment in an example_test.go file. A file that does not parse may count a comment as
// other, or as helper in a test file.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/scanner"
	"go/token"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/fwilkerson/practices/internal/style"
)

type count struct {
	code, fake, test, bench, generated, comment int
	// byKind holds the count of the comment lines of each kind.
	byKind [numKinds]int
}

func (c *count) add(o count) {
	c.code += o.code
	c.fake += o.fake
	c.test += o.test
	c.bench += o.bench
	c.generated += o.generated
	c.comment += o.comment
	for k, n := range o.byKind {
		c.byKind[k] += n
	}
}

type row struct {
	name string
	count
}

func main() {
	byKind := flag.Bool("comments", false, "print the comment lines alone, by what each documents")
	flag.Parse()
	roots := flag.Args()
	if len(roots) == 0 {
		roots = []string{"."}
	}

	var rows []row
	var all count
	for _, root := range roots {
		children, total, err := tally(root)
		if err != nil {
			log.Fatal(err)
		}

		rows = append(rows, children...)
		rows = append(rows, row{root, total}, row{})
		all.add(total)
	}

	if len(roots) > 1 {
		rows = append(rows, row{"total", all})
	}

	report(os.Stdout, rows, *byKind)
}

// tally returns a row for each subdirectory of root. A last row holds root's own Go files, if it has any. It also
// returns root's total.
func tally(root string) ([]row, count, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, count{}, err
	}

	own := row{name: filepath.Join(root, "*.go")}
	var rows []row
	var total count
	for _, e := range entries {
		if skip(e) {
			continue
		}

		path := filepath.Join(root, e.Name())
		c, err := tree(path)
		if err != nil {
			return nil, count{}, err
		}

		if e.IsDir() {
			rows = append(rows, row{path, c})
		} else {
			own.add(c)
		}

		total.add(c)
	}

	if own.count != (count{}) {
		rows = append(rows, own)
	}

	return rows, total, nil
}

// tree counts every Go file under root, which may itself be a file.
func tree(root string) (total count, err error) {
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case path != root && skip(d):
			return filepath.SkipDir
		case d.IsDir() || !strings.HasSuffix(path, ".go"):
			return nil
		}

		c, err := file(path)
		total.add(c)

		return err
	})

	return total, err
}

// skip reports whether e is a directory that ./... skips: testdata, vendor, or a name that starts with . or _.
func skip(e fs.DirEntry) bool {
	dir := e.Name()
	return e.IsDir() &&
		(strings.HasPrefix(dir, ".") || strings.HasPrefix(dir, "_") || dir == "testdata" || dir == "vendor")
}

func file(path string) (count, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return count{}, err
	}

	c, err := lines(src)
	switch {
	case err != nil:
		return count{}, fmt.Errorf("%s: %w", path, err)
	case style.Generated(src):
		return count{generated: c.code + c.comment}, nil
	}

	if c.byKind, err = commentKinds(path, src); err != nil {
		return count{}, fmt.Errorf("%s: %w", path, err)
	}

	return codeToColumn(c, path), nil
}

// codeToColumn moves c's code lines to the column for path's kind of file: comment, bench, test or fake. Any other
// file keeps them as code.
func codeToColumn(c count, path string) count {
	switch {
	case filepath.Base(path) == "example_test.go":
		c.comment, c.code = c.comment+c.code, 0
		c.byKind = [numKinds]int{example: c.comment}
	case strings.HasSuffix(path, "_bench_test.go"):
		c.bench, c.code = c.code, 0
	case isTest(path):
		c.test, c.code = c.code, 0
	case filepath.Base(path) == "fake.go":
		c.fake, c.code = c.code, 0
	}

	return c
}

// lines counts each line of src as code, comment or blank. A line with any code is code. A line with only a comment
// is comment.
func lines(src []byte) (count, error) {
	kinds, err := lineKinds(src)
	if err != nil {
		return count{}, err
	}

	var c count
	for _, k := range kinds {
		switch k {
		case codeLine:
			c.code++
		case commentLine:
			c.comment++
		}
	}

	return c, nil
}

// A line that is not blank is one of these kinds. codeLine is the greater, so a line with both counts as code.
const (
	commentLine = iota + 1
	codeLine
)

// lineKinds returns the kind of each line of src, indexed by line number from 1. A blank line's kind is 0. The slice
// may end with a blank entry past the last line.
func lineKinds(src []byte) ([]int, error) {
	kinds := make([]int, bytes.Count(src, []byte("\n"))+2)

	var errs scanner.ErrorList
	f := token.NewFileSet().AddFile("", -1, len(src))
	var s scanner.Scanner

	s.Init(f, src, errs.Add, scanner.ScanComments)
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}

		if tok == token.SEMICOLON && lit == "\n" {
			continue // The scanner inserted this semicolon, so no one wrote it.
		}

		kind := codeLine
		if tok == token.COMMENT {
			kind = commentLine
		}

		first := f.PositionFor(pos, false).Line // A //line comment renumbers the lines that f.Line reports.
		for l := first; l <= first+strings.Count(lit, "\n"); l++ {
			kinds[l] = max(kinds[l], kind)
		}
	}

	return kinds, errs.Err()
}

// report writes a table to w: a line of headings, then a line for each of rows. A row with no name is a blank line.
// The table is the first of the package doc. With byKind, it is the -comments table.
func report(w io.Writer, rows []row, byKind bool) {
	heads := []string{"code", "fake", "test", "bench", "generated", "comment", "test%", "comment%"}
	if byKind {
		heads = kindNames[:]
	}

	width := len("total")
	for _, r := range rows {
		width = max(width, len(r.name))
	}

	line := func(name string, cells []any) {
		_, _ = fmt.Fprintf(w, "%-*s", width, name)
		for i, c := range cells {
			_, _ = fmt.Fprintf(w, " %*v", max(6, len(heads[i])+1), c)
		}

		_, _ = fmt.Fprintln(w)
	}

	titles := make([]any, len(heads))
	for i, h := range heads {
		titles[i] = h
	}

	line("", titles)
	for _, r := range rows {
		if r.name == "" {
			_, _ = fmt.Fprintln(w)
			continue
		}

		line(r.name, r.cells(byKind))
	}
}

// cells returns c's cells in a row of report's table, in the order of its headings. With byKind, they are c's nine
// kinds. Otherwise they are c's six columns and the two percentages.
func (c count) cells(byKind bool) []any {
	if !byKind {
		return []any{c.code, c.fake, c.test, c.bench, c.generated, c.comment,
			percent(c.test, c.code), percent(c.comment, c.code+c.fake+c.test+c.bench)}
	}

	cells := make([]any, numKinds)
	for k, n := range c.byKind {
		cells[k] = n
	}

	return cells
}

func percent(n, of int) string {
	if of == 0 {
		return "-"
	}

	return fmt.Sprintf("%d%%", 100*n/of)
}
