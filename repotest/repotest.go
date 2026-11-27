// Package repotest holds the tests that check a whole repository by the guide's "Mechanical checks". A project's
// root test file calls each one it wants:
//
//	func TestStyle(t *testing.T)  { repotest.Style(t) }
//	func TestModern(t *testing.T) { repotest.Modern(t) }
//	func TestGuide(t *testing.T)  { repotest.Guide(t, "docs/guide.md") }
//	func TestNames(t *testing.T)  { repotest.Names(t, "README.md", "docs/practices.md", ".claude/agents/*.md") }
//	func TestLinks(t *testing.T)  { repotest.Links(t, "README.md", "docs/practices.md", ".claude/agents/*.md") }
//	func TestHealth(t *testing.T) { repotest.Health(t, held) }
//	func TestAgent(t *testing.T)  { repotest.AgentCheck(t, "go tool layout -l") }
//
//	// TestContext holds the words that every session loads.
//	func TestContext(t *testing.T) { repotest.Context(t, map[string]int{"CLAUDE.md": 300}) }
//
//	// held is the score of each file under 10. Each stays until its failures are fixed.
//	var held = map[string]string{"internal/feed/feed.go": "9"}
//
// Each test reads the working directory, which go test sets to the test's own directory. So the test file sits at
// the repository's root. [Style] and [Health] run this module's commands with go tool, so the project's go.mod
// names both in its tool lines.
//
// [Facts] is the one check a package's own test calls. It holds each number the package doc states to the code:
//
//	func TestFacts(t *testing.T) {
//		repotest.Facts(t, map[string]bool{
//			"waits 10 s for a reply": wait == 10*time.Second,
//			"keeps the last 64 KiB":  kept == 64<<10,
//		})
//	}
package repotest

import (
	"os"
	"os/exec"
	"regexp"
	"testing"

	"github.com/fwilkerson/practices"
	"github.com/fwilkerson/practices/claim"
)

// Style fails t while go tool style -l finds a problem in the repository. Its message names the fix.
func Style(t testing.TB) {
	t.Helper()
	if out, err := exec.Command("go", "tool", "style", "-l", ".").CombinedOutput(); err != nil {
		t.Errorf("go tool style -l .: %v\n%s\nRun go tool style . to fix the formatting and the blank lines. "+
			"Fix a wide line or a long sentence by hand.", err, out)
	}
}

// Modern fails t while go fix would change the code, such as to use min or range over an int. Its message names the
// fix.
func Modern(t testing.TB) {
	t.Helper()
	out, err := exec.Command("go", "fix", "-diff", "./...").CombinedOutput()
	if err != nil || len(out) > 0 {
		t.Errorf("go fix -diff ./...: %v\n%s\nRun go fix ./... to apply the changes.", err, out)
	}
}

// Guide fails t while the file at path differs from the guide of the practices module that go.mod names. A project's
// agents read that file, so each judges by the guide at that version. Its message names the fix.
func Guide(t testing.TB, path string) {
	t.Helper()
	got, err := os.ReadFile(path)
	switch {
	case err != nil:
		t.Errorf("%v: run go tool guide > %s", err, path)
	case string(got) != practices.Guide:
		t.Errorf("%s differs from the guide: run go tool guide > %s", path, path)
	}
}

// Health fails t when a file's score from go tool health differs from its score in held. held maps each file that
// scores under 10 to its score, so a file that held omits must score 10. A key is the path that go tool health
// prints, such as "order/order.go". go tool health skips a generated file, so held never names one. Its message names
// the fix.
func Health(t testing.TB, held map[string]string) {
	t.Helper()
	out, err := exec.Command("go", "tool", "health", ".").CombinedOutput()

	// The command exits 1 while a file scores under 10. Only a run that printed no score could not run.
	got := scores(string(out))
	if err != nil && len(got) == 0 {
		t.Fatalf("go tool health .: %v\n%s", err, out)
	}

	if len(held) == 0 && len(got) == 0 {
		return
	}

	if diff := claim.Diff(held, got); diff != "" {
		t.Errorf("go tool health's scores differ (-held +got):\n%s\n%s\nThe code changed, so fix the code, or bring "+
			"the rule to the repository's owner. Never raise a held score by hand.", diff, out)
	}
}

// score matches the line go tool health prints for a file under 10: the score, two spaces, then the path.
var score = regexp.MustCompile(`(?m)^ ?(\d+) {2}(\S+)$`)

// scores reads the score of each file under 10 from what go tool health printed.
func scores(out string) map[string]string {
	got := map[string]string{}
	for _, m := range score.FindAllStringSubmatch(out, -1) {
		got[m[2]] = m[1]
	}

	return got
}
