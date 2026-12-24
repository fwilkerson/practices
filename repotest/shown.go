package repotest

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/claim"
	"github.com/fwilkerson/practices/internal/prose"
)

// Shown fails t when your program can print a message that no test shows, such as "no order %d" in a call of
// fmt.Errorf. A test shows a message when it passes the program's output to package capture.
//
// held maps a file to its count of such messages, and a file that is not in held must have none:
//
//	repotest.Shown(t, map[string]int{"cmd/feed/main.go": 3})
//
// Start with the counts that the first failure prints, and lower each as your tests show more. To list the messages
// of a file, drop its row and run the test.
//
// Shown also fails on a capture whose top-level test you renamed or deleted. It does not report the capture of a
// deleted subtest. Delete that file by hand, since its messages still count as shown.
//
// A message is a string constant with a letter in it, in a Go file that is neither a test nor generated. The code
// passes the message, alone or joined to other text, to one of these:
//
//   - a func of fmt, log or testing that prints, such as fmt.Errorf
//   - errors.New, http.Error, and a usage of package flag
//   - panic, print and println
//   - a func of your module that passes its parameter, or a field, on to one of these
//
// Shown misses a message that a local variable holds first.
//
// A capture holds a message when one call of capture.Text or capture.Page saved it, with anything in place of a verb
// such as %d. The capture may be of any package. So when two packages have the same message, a capture of one counts
// for both, and a message such as "pending" can count by chance.
//
// To leave out a message that no user sees, write the comment //prose:internal at the end of its line, or alone on the
// line above.
func Shown(t testing.TB, held map[string]int) {
	t.Helper()
	unshown, err := prose.Unshown(".")
	claim.Must(t, err)

	stale, err := prose.Stale(".")
	claim.Must(t, err)

	for _, path := range stale {
		t.Errorf("%s: no test of its package has the name of this capture. Delete the file, or rename it for the "+
			"test that writes it now.", path)
	}

	got := map[string]int{}
	for path := range held {
		got[path] = 0
	}

	for _, l := range unshown {
		got[l.Path]++
	}

	if !maps.Equal(held, got) {
		var added strings.Builder
		for _, l := range unshown {
			if got[l.Path] > held[l.Path] {
				fmt.Fprintf(&added, "%s:%d: %q\n", l.Path, l.Line, l.Text)
			}
		}

		t.Errorf("the count of messages that no capture holds differs (-held +got):\n%s\n%sShow each new message "+
			"in a test, with package capture, or end its line with %s if no user sees it. Where a count fell, "+
			"lower it in held.", claim.Diff(held, got), &added, prose.Internal)
	}
}
