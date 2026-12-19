package repotest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/claim"
	"github.com/fwilkerson/practices/internal/prose"
)

// Shown fails t when the count of messages that no capture holds, in a file of the module, differs from its count in
// held. A message is a string literal that the program can show its user, and go tool prose -unshown lists each one.
// held maps each file that holds such a message to its count, so a file that held omits must hold none. A project
// that adopts this check holds every count at first, and lowers each as its tests capture more. Shown also fails on a
// capture that no test of its package is named for. Its message names the fix.
func Shown(t testing.TB, held map[string]int) {
	t.Helper()
	_, unshown, err := prose.Unshown(".")
	claim.Must(t, err)

	stale, err := prose.Stale(".")
	claim.Must(t, err)

	for _, path := range stale {
		t.Errorf("%s: no test of its package has the name of this capture. Delete the file, or rename it for the "+
			"test that writes it now.", path)
	}

	got := map[string]int{}
	for _, l := range unshown {
		got[l.Path]++
	}

	if len(held) == 0 && len(got) == 0 {
		return
	}

	if diff := claim.Diff(held, got); diff != "" {
		var listed strings.Builder
		for _, l := range unshown {
			if got[l.Path] > held[l.Path] {
				fmt.Fprintf(&listed, "%s:%d: %q\n", l.Path, l.Line, l.Text)
			}
		}

		t.Errorf("the count of messages that no capture holds differs (-held +got):\n%s\n%sShow each new message "+
			"in a test, with package capture, or end its line with %s if no user sees it. Where a count fell, "+
			"lower it in held.", diff, &listed, prose.Internal)
	}
}
