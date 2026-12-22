// Command style enforces the rules that gofmt leaves out, so no reviewer has to judge them. With -l it changes
// nothing, lists what is wrong, and exits 1 if anything is:
//
//	$ go tool style -l .
//	order/order.go:10: a sentence in this comment has more than 25 words. Reword it, and split it only between ideas.
//	order/order.go:16: the line breaks this rule: a blank line follows a closing brace
//
// Without -l it fixes the formatting, the blank lines and the order in place. It lists only the problems left, and
// exits 1 if it lists one:
//
//	$ go tool style .
//	order/order.go:10: a sentence in this comment has more than 25 words. Reword it, and split it only between ideas.
//
// The rules:
//
//   - A file is formatted as gofmt formats it.
//   - An if that checks what the statement above it assigned sits directly under it.
//   - Otherwise a blank line follows a block's closing brace.
//   - A line is at most 120 columns wide, a tab counting as 4. A row of a table may be wider.
//   - A sentence in a comment has at most 25 words. A list item, an indented line or an example's output may be
//     longer.
//   - A sentence in a Markdown file, or in a line of a capture, has at most 25 words.
//   - The declarations of a file are in the order below.
//
// An if with no init checks the statement above it when its condition uses a name that statement assigns.
// A table is a composite literal over several lines, and each element starts a row. A sentence ends at a word that
// ends in a period, a question mark or an exclamation mark. A block comment and a directive such as //go:embed are not
// read.
//
// The order of a file's declarations, where names sort as plain strings, so URL comes before Update:
//
//  1. Constants and variables, as they were written.
//  2. Types, by name. Under each type go its constants: a const block whose first line names the type.
//  3. In a main package, each init as they were written, then main.
//  4. In a test file, the functions that go test runs, by name.
//  5. Constructors and methods, grouped by the name of their type. In a group, the constructors come first, then the
//     public methods, then the private ones, each by name.
//  6. Public functions, by name.
//  7. Private functions, by name. In a package other than main, init is one of them.
//
// A constructor is a function such as NewCart, whose first result is a Cart or a *Cart of the same file.
//
// A comment right above a declaration, or on its last line, moves with it. A comment above every declaration stays
// there, when a blank line parts it from the first. Any other comment that stands alone stops the fix of the order,
// since style cannot tell what the comment is about. Then style lists the comment's line.
//
// It reads each directory it is given, or the working directory. It skips the directories that ./... skips:
// testdata, vendor, and each name that starts with . or _. It skips a generated file too, so it never rewrites one.
// A line above the package clause of such a file matches the pattern at https://go.dev/s/generatedcode.
//
// Under each directory, it also reads the captures, which package capture writes under testdata/shown. A capture
// holds what a test saw the program show its user. It reads a Markdown file only when it is given the file's path, so
// a project names the docs it holds to the limit:
//
//	$ go tool style -l . README.md
//	README.md:3: a sentence that starts here has more than 25 words. Reword it, and split it only between ideas.
//
// In a Markdown file, a code span counts as one word. A heading, a code block, a row of a table, an HTML comment and a
// front matter are not read. A paragraph or a list item ends a sentence, and so does a line of a capture. In a capture,
// a colon or a semicolon that a space follows ends one too. So each clause of a message that chains them, as a Go error
// does, is counted alone.
//
// Where to break a long run of statements into steps is still the writer's call.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/fwilkerson/practices/internal/prose"
	"github.com/fwilkerson/practices/internal/style"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("style: ")
	list := flag.Bool("l", false, "list what is wrong and change nothing")
	flag.Parse()
	roots := flag.Args()
	if len(roots) == 0 {
		roots = []string{"."}
	}

	wrong := false
	for _, root := range roots {
		printed, err := check(root, *list)
		if err != nil {
			log.Fatal(err)
		}

		wrong = wrong || printed
	}

	if wrong {
		os.Exit(1)
	}
}

// check styles the Go files under root, a directory, and lists each long sentence of the captures under it. Where
// root is a Markdown file, it lists that file's long sentences. It reports whether it printed a problem.
func check(root string, list bool) (bool, error) {
	if strings.HasSuffix(root, ".md") {
		return long(root, style.LongInMarkdown)
	}

	wrong := false
	err := style.Walk(root, func(path string, src []byte) error {
		printed, err := fix(path, src, list)
		wrong = wrong || printed

		return err
	})
	if err != nil {
		return false, err
	}

	captures, err := prose.Captures(root)
	for _, path := range captures {
		printed, readErr := long(path, style.LongInCapture)
		wrong, err = wrong || printed, errors.Join(err, readErr)
	}

	return wrong, err
}

// fix writes the file at path, which holds src, styled. It prints each problem it cannot fix. With list, it prints
// every problem and writes nothing. It reports whether it printed any.
func fix(path string, src []byte, list bool) (bool, error) {
	out, problems, err := style.Check(path, src)
	if err != nil {
		return false, err
	}

	if !list && string(out) != string(src) {
		if err := os.WriteFile(path, out, 0o644); err != nil {
			return false, err
		}

		// The fix moved lines, so look up where each problem it left is now.
		if _, problems, err = style.Check(path, out); err != nil {
			return false, err
		}
	}

	printed := false
	for _, p := range problems {
		if list || !p.Fixed {
			fmt.Printf("%s:%d: %s\n", path, p.Line, p.Msg)
			printed = true
		}
	}

	return printed, nil
}

// long prints msg for each sentence of more than 25 words in the Markdown file or the capture at path. It reports
// whether it printed any.
func long(path, msg string) (bool, error) {
	src, err := os.ReadFile(path)
	problems := style.LongSentences(prose.Text(path, src), msg)
	for _, p := range problems {
		fmt.Printf("%s:%d: %s\n", path, p.Line, p.Msg)
	}

	return len(problems) > 0, err
}
