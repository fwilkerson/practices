package prose

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// A capture is a file of captureDir, under the directory of its test's package, whose name ends in captureExt.
const captureDir, captureExt = "testdata/shown", ".txtar"

// State is one state of a capture: its name, and the text that the program showed its user in it.
type State struct{ Name, Text string }

// CaptureFile returns the path of the capture that test writes, under the directory of test's package. test is a
// name as testing.T's Name returns it.
func CaptureFile(test string) string {
	return filepath.Join(filepath.FromSlash(captureDir), filepath.FromSlash(test)+captureExt)
}

// isCapture reports whether the file at path is a capture.
func isCapture(path string) bool {
	return strings.HasSuffix(path, captureExt) && strings.Contains(filepath.ToSlash(path), captureDir+"/")
}

// Capture returns the text of a capture that test wrote, which holds states in their order. Its first line names
// test. Each state starts with a line that holds its name between two pairs of dashes, as a txtar archive's file does.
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

// stateLine matches the line that starts a state of a capture, and holds the state's name.
var stateLine = regexp.MustCompile(`^-- (.*) --$`)

// shownLine is a line of a capture's state, which is not blank, and its number.
type shownLine struct {
	line  int
	text  string
	state string
}

// captureLines returns each line of a state in src, a capture, that is not blank.
func captureLines(src string) []shownLine {
	var lines []shownLine
	state := ""
	for i, line := range strings.Split(src, "\n") {
		if m := stateLine.FindStringSubmatch(line); m != nil {
			state = m[1]
			continue
		}

		if i > 0 && strings.TrimSpace(line) != "" {
			lines = append(lines, shownLine{line: i + 1, text: line, state: state})
		}
	}

	return lines
}

// Stale returns the path of each capture under root whose test no test file of its package declares. A test that
// is renamed or deleted leaves such a capture, which no run writes again.
func Stale(root string) ([]string, error) {
	var stale []string
	err := walk(root, func(path string) error {
		if !isCapture(path) {
			return nil
		}

		dir, name, _ := strings.Cut(filepath.ToSlash(path), captureDir+"/")
		test, _, _ := strings.Cut(strings.TrimSuffix(name, captureExt), "/")
		declared, err := declaresTest(filepath.FromSlash(dir+"."), test)
		if !declared {
			stale = append(stale, path)
		}

		return err
	})

	return stale, err
}

// declaresTest reports whether a test file in dir declares a func named test.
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

// readCaptures returns the lines of each capture under root, by state, with each run of space made one space. A
// state's lines join into one text, so a message that spans lines matches.
func readCaptures(root string) ([]string, error) {
	var states []string
	err := walk(root, func(path string) error {
		if !isCapture(path) {
			return nil
		}

		src, err := os.ReadFile(path)
		by := map[string][]string{}
		var order []string
		for _, l := range captureLines(string(src)) {
			if _, ok := by[l.state]; !ok {
				order = append(order, l.state)
			}

			by[l.state] = append(by[l.state], l.text)
		}

		for _, s := range order {
			states = append(states, words(strings.Join(by[s], " ")))
		}

		return err
	})

	return states, err
}
