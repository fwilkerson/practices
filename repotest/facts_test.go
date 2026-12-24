package repotest

import (
	"strings"
	"testing"

	"github.com/fwilkerson/practices/capture"
	"github.com/fwilkerson/practices/claim"
)

// TestStaleFacts plants a package whose doc states two numbers, over two lines. One row holds, one names a number
// the code moved, and one names a phrase the doc lacks. Only files that are no part of the doc hold that phrase.
func TestStaleFacts(t *testing.T) {
	root := t.TempDir()
	write(t, root, "feed.go", "// Package feed reads a feed. It waits 10 s for a reply, and keeps the last\n"+
		"// 64 KiB of each.\npackage feed\n")
	write(t, root, "feed_test.go", "// Package feed says it retries 3 times.\npackage feed\n")
	write(t, root, "_old.go", "// Package feed retries 3 times.\npackage feed\n")

	t.Chdir(root)
	got := failures(func(t testing.TB) {
		Facts(t, map[string]bool{
			"waits 10 s for a reply": true,
			"keeps the last 64 KiB":  false,
			"retries 3 times":        true,
		})
	})

	want := []string{
		`the package doc says "keeps the last 64 KiB", which the code no longer holds. Change the doc and its row ` +
			`together.`,
		`the package doc no longer says "retries 3 times". State it there, or drop its row.`,
	}
	if diff := claim.Diff(want, got); diff != "" {
		t.Errorf("Facts' problems differ (-want +got):\n%s", diff)
	}

	capture.Text(t, "a doc whose number moved, and a row whose phrase the doc lacks", strings.Join(got, "\n"))
}

// TestStaleFactsNoDoc holds that a directory with no package doc fails. So a test in the wrong place never
// passes.
func TestStaleFactsNoDoc(t *testing.T) {
	t.Chdir(t.TempDir())
	got := failures(func(t testing.TB) { Facts(t, map[string]bool{"waits 10 s": true}) })
	if len(got) != 1 {
		t.Fatalf("Facts reported %q, want one problem for a directory with no package doc", got)
	}

	capture.Text(t, "a directory with no package doc", got[0])
}
