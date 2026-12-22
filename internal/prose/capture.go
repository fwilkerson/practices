package prose

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"iter"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const captureDir, captureExt = "testdata/shown/", ".txtar"

var (
	stateLine = regexp.MustCompile(`^-- (.*) --$`)

	// clauseEnd splits "read cart: open cart.json: no such file" into three clauses, and leaves 12:30 whole.
	clauseEnd = regexp.MustCompile(`[:;] `)
)

// State is one thing that a test saw the program show. Name says what the user did or saw, such as "an empty cart".
type State struct{ Name, Text string }

type captureLine struct {
	number      int
	state, text string
}

// Capture returns the content of the capture of a test, with the states in the order given.
func Capture(test string, states []State) []byte {
	b := fmt.Appendf(nil, "%s shows each state below. go test writes this file again on each run.\n", test)
	for _, s := range states {
		b = fmt.Appendf(b, "-- %s --\n%s", s.Name, s.Text)
		if !strings.HasSuffix(s.Text, "\n") {
			b = append(b, '\n')
		}
	}

	return b
}

// CaptureFile returns the path of the capture of a test, from the directory of the test's package. test is the name
// that t.Name returns:
//
//	TestRefund                testdata/shown/TestRefund.txtar
//	TestRefund/a_user's_card  testdata/shown/TestRefund/a_user_s_card.txtar
//	TestInit/.kiln/kiln.json  testdata/shown/TestInit/-.kiln/kiln.json.txtar
//
// An underscore replaces each character that go get refuses in a file name, such as a quote. If the names of two
// subtests differ only in such characters, both get one path, and the later capture overwrites the other. A dash goes
// before a name that starts with . or _, since [Captures] skips a directory of such a name.
func CaptureFile(test string) string {
	// go get refuses a module that holds a file with any other character in its name, such as a quote.
	const accepted = "/!#$%&()+,-.=@[]^_{}~ 0123456789"
	name := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || strings.ContainsRune(accepted, r) {
			return r
		}

		return '_'
	}, test)

	// go get also refuses a directory whose name ends in a period.
	name = strings.ReplaceAll(name, "./", "_/")

	parts := strings.Split(name, "/")
	for i, part := range parts {
		// Captures never looks in a directory such as .kiln, and a file with no name would be a bare ".txtar".
		if part == "" || strings.ContainsAny(part[:1], "._") {
			parts[i] = "-" + part
		}
	}

	return filepath.FromSlash(captureDir + strings.Join(parts, "/") + captureExt)
}

// Captures returns the path of each capture under root, such as shop/testdata/shown/TestRefund.txtar for the root shop.
// It skips each directory that is named vendor, or whose name starts with . or _. root may also be a file, and Captures
// then returns it if it is a capture.
func Captures(root string) ([]string, error) {
	var captures []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		// The root may be ".", which starts with a dot too.
		if d.IsDir() && path != root {
			if name := d.Name(); strings.ContainsAny(name[:1], "._") || name == "vendor" {
				return filepath.SkipDir
			}
		}

		if !d.IsDir() && isCapture(path) {
			captures = append(captures, path)
		}

		return nil
	})

	return captures, err
}

// Stale returns those paths of [Captures] whose test or subtest you renamed or deleted.
//
// Stale runs no test. A subtest counts as gone when no string in the Go files of its package gives its name. So a
// subtest that a build tag or an if leaves out is not gone. The "%d items" of a call of fmt.Sprintf gives the name
// "2 items". Stale keeps each capture of a test whose t.Run takes a name from elsewhere, such as from os.ReadDir. A
// deleted subtest is missed while another string of the package still gives its name.
func Stale(root string) ([]string, error) {
	captures, err := Captures(root)
	if err != nil {
		return nil, err
	}

	var stale []string
	packages := packageSubtests{}
	for _, path := range captures {
		// TestCart in the directory shop wrote shop/testdata/shown/TestCart/an_empty_cart.txtar.
		dir, name, _ := strings.Cut(filepath.ToSlash(path), captureDir)
		dir = filepath.FromSlash(dir)
		test, subtest, isSubtest := strings.Cut(strings.TrimSuffix(name, captureExt), "/")
		exists, err := declaresTest(dir, test)
		if err != nil {
			return nil, err
		}

		if exists && isSubtest {
			exists, err = packages.mayHave(dir, test, subtest)
			if err != nil {
				return nil, err
			}
		}

		if !exists {
			stale = append(stale, path)
		}
	}

	return stale, nil
}

func captureLines(src string) []captureLine {
	var lines []captureLine
	state := ""
	for i, line := range strings.Split(src, "\n") {
		if m := stateLine.FindStringSubmatch(line); m != nil {
			state = m[1]
			continue
		}

		// The first line is the header that Capture writes, and not the program's text.
		if i > 0 && strings.TrimSpace(line) != "" {
			lines = append(lines, captureLine{number: i + 1, state: state, text: line})
		}
	}

	return lines
}

func captureText(src string) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		for _, l := range captureLines(src) {
			for _, clause := range clauseEnd.Split(l.text, -1) {
				// The empty line keeps the words of two clauses from being counted as one sentence.
				if !yield(l.number, clause) || !yield(l.number, "") {
					return
				}
			}
		}
	}
}

func declaresTest(dir, test string) (bool, error) {
	files, _ := filepath.Glob(filepath.Join(dir, "*_test.go"))
	for _, file := range files {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if err != nil {
			return false, err
		}

		if slices.ContainsFunc(f.Decls, func(d ast.Decl) bool {
			fn, ok := d.(*ast.FuncDecl)
			return ok && fn.Recv == nil && fn.Name.Name == test
		}) {
			return true, nil
		}
	}

	return false, nil
}

func isCapture(path string) bool {
	return strings.HasSuffix(path, captureExt) && strings.Contains(filepath.ToSlash(path), captureDir)
}
