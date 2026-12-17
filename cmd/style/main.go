// Command style enforces the rules that gofmt leaves out, so no reviewer has to judge them. With -l it changes
// nothing, lists what is wrong, and exits 1 if anything is:
//
//	$ go tool style -l .
//	order/order.go:10: a sentence in this comment has more than 25 words. Reword it, and split it only between ideas.
//	order/order.go:16: a blank line follows a closing brace
//
// Without -l it fixes formatting and blank lines in place. It lists only the wide lines and long sentences left,
// and exits 1 if it lists one:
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
//
// An if with no init checks the statement above it when its condition uses a name that statement assigns.
// A table is a composite literal over several lines, and each element starts a row. A sentence ends at a word that
// ends in a period, a question mark or an exclamation mark. A block comment and a directive such as //go:embed are not
// read.
//
// It reads each directory it is given, or the working directory. It skips the directories that ./... skips:
// testdata, vendor, and each name that starts with . or _. It skips a generated file too, so it never rewrites one.
// A line above the package clause of such a file matches the pattern at https://go.dev/s/generatedcode.
//
// Where to break a long run of statements into steps is still the writer's call.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/fwilkerson/practices/internal/style"
)

func main() {
	list := flag.Bool("l", false, "list what is wrong and change nothing")
	flag.Parse()
	roots := flag.Args()
	if len(roots) == 0 {
		roots = []string{"."}
	}

	wrong := false
	for _, root := range roots {
		err := style.Walk(root, func(path string, src []byte) error {
			printed, err := fix(path, src, *list)
			wrong = wrong || printed

			return err
		})
		if err != nil {
			log.Fatal(err)
		}
	}

	if wrong {
		os.Exit(1)
	}
}

// fix writes the file at path, which holds src, styled. It prints each problem it cannot fix. With list, it prints
// every problem and writes nothing. It reports whether it printed any.
func fix(path string, src []byte, list bool) (bool, error) {
	out, problems, err := style.Check(path, src)
	if err != nil {
		return false, err
	}

	printed := false
	for _, p := range problems {
		if list || !p.Fixed {
			fmt.Printf("%s:%d: %s\n", path, p.Line, p.Msg)
			printed = true
		}
	}

	if list || string(out) == string(src) {
		return printed, nil
	}

	return printed, os.WriteFile(path, out, 0o644)
}
