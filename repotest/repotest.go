// Package repotest holds the tests that check a whole repository by the guide's "Mechanical checks". A project's
// root test file calls each one it wants:
//
//	func TestStyle(t *testing.T)  { repotest.Style(t, "README.md", "docs/practices.md") }
//	func TestModern(t *testing.T) { repotest.Modern(t) }
//	func TestGuide(t *testing.T)  { repotest.Guide(t, "docs/guide.md") }
//	func TestProse(t *testing.T)  { repotest.ProseAgent(t) }
//	func TestNames(t *testing.T)  { repotest.Names(t, "README.md", "docs/practices.md", ".claude/agents/*.md") }
//	func TestLinks(t *testing.T)  { repotest.Links(t, "README.md", "docs/practices.md", ".claude/agents/*.md") }
//	func TestHealth(t *testing.T) { repotest.Health(t, held) }
//	func TestDead(t *testing.T)   { repotest.Dead(t) }
//	func TestParams(t *testing.T) { repotest.Params(t) }
//	func TestAgent(t *testing.T)  { repotest.AgentCheck(t, "go tool layout -l") }
//	func TestShown(t *testing.T)  { repotest.Shown(t, unshown) }
//
//	// outside lists the modules that each package may import.
//	func TestOutside(t *testing.T) { repotest.Outside(t, outside) }
//	var outside = map[string][]string{"internal/feed": {"github.com/coder/websocket"}}
//
//	// TestContext holds the words that every session loads.
//	func TestContext(t *testing.T) { repotest.Context(t, map[string]int{"CLAUDE.md": 300}) }
//
//	// held is the score of each file under 10. Each stays until its failures are fixed.
//	var held = map[string]string{"internal/feed/feed.go": "9"}
//
//	// unshown is the count of messages in each file that no capture holds.
//	var unshown = map[string]int{"cmd/feed/main.go": 3}
//
// Each test reads the working directory, which go test sets to the test's own directory. So the test file sits at
// the repository's root. [Style] and [Health] run this module's commands with go tool, so the project's go.mod
// names both in its tool lines. [Dead] and [Params] run two tools of other modules the same way:
// golang.org/x/tools/cmd/deadcode and mvdan.cc/unparam. Where go.mod lacks one, the failure names the command that
// adds it.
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
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/fwilkerson/practices"
	"github.com/fwilkerson/practices/claim"
)

// score matches the line go tool health prints for a file under 10: the score, two spaces, then the path.
var score = regexp.MustCompile(`(?m)^ ?(\d+) {2}(.+)$`)

// Dead fails t on a func that no command and no test of the module reaches. deadcode -test lists each one. A func
// that only another module calls is listed too, until a test or an Example calls it. Its message names the fix.
func Dead(t testing.TB) {
	t.Helper()
	listed(t, "Delete each func, or call it from a test.", "golang.org/x/tools/cmd/deadcode", "-test", "./...")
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

// Modern fails t while go fix would change the code, such as to use min or range over an int. Its message names the
// fix.
func Modern(t testing.TB) {
	t.Helper()
	out, err := exec.Command("go", "fix", "-diff", "./...").CombinedOutput()
	if err != nil || len(out) > 0 {
		t.Errorf("go fix -diff ./...: %v\n%s\nRun go fix ./... to apply the changes.", err, out)
	}
}

// Params fails t on a parameter that its func never reads, or that every call gives the same value. It fails too on
// a result that no call reads, or that is always the same value. unparam lists each one. It skips an exported func,
// which another module may call, and a func whose body is a stub. Its message names the fix.
func Params(t testing.TB) {
	t.Helper()
	listed(t, "Drop each parameter or result, or use it.", "mvdan.cc/unparam", "./...")
}

// ProseAgent fails t while .claude/agents/prose.md does not start with the prose agent of the practices module that
// go.mod names. A project writes its own rules after that text, and ProseAgent does not check them. Its message names
// the fix.
func ProseAgent(t testing.TB) {
	t.Helper()
	const path, fix = ".claude/agents/prose.md", "run go run -mod=mod github.com/fwilkerson/practices/cmd/adopt"
	got, err := os.ReadFile(path)
	switch {
	case err != nil:
		t.Errorf("%v: %s", err, fix)
	case !strings.HasPrefix(string(got), practices.ProseAgent):
		t.Errorf("%s does not start with the practices module's prose agent: %s. That writes over each line above the "+
			"file's comment line, and keeps the project's own rules below it.", path, fix)
	}
}

// Style fails t while go tool style -l finds a problem in the repository's Go files and captures, or in docs. Each of
// docs is a path or a glob of Markdown files, as [Names] takes them. Its message names the fix.
func Style(t testing.TB, docs ...string) {
	t.Helper()
	args := []string{"tool", "style", "-l", "."}
	for _, pattern := range docs {
		found, _ := filepath.Glob(pattern)
		if len(found) == 0 {
			t.Errorf("%s matches no file. Fix the path, or drop it from the test.", pattern)
		}

		args = append(args, found...)
	}

	if out, err := exec.Command("go", args...).CombinedOutput(); err != nil {
		t.Errorf("go %s: %v\n%s\nRun go tool style . to fix the formatting, the blank lines and the order. Fix a "+
			"wide line or a long sentence by hand.", strings.Join(args, " "), err, out)
	}
}

// listed runs the tool at the import path tool with go tool. It fails t when the tool prints a line to its standard
// output, since deadcode exits 0 on a finding. On the standard error, go names each module it downloads, which is no
// finding. t's error holds the lines, then fix, which says how to clear a finding. Where go.mod
// names no such tool, the error names the command that adds it.
func listed(t testing.TB, fix, tool string, args ...string) {
	t.Helper()
	var found, failed bytes.Buffer
	cmd := exec.Command("go", append([]string{"tool", tool}, args...)...)
	cmd.Stdout, cmd.Stderr = &found, &failed
	err := cmd.Run()

	switch {
	case strings.Contains(failed.String(), "no such tool"):
		t.Errorf("%sRun go get -tool %s to add it.", &failed, tool)
	case found.Len() > 0:
		t.Errorf("%s%s", &found, fix)
	case err != nil:
		t.Errorf("go tool %s: %v\n%s", tool, err, &failed)
	}
}

// scores reads the score of each file under 10 from what go tool health printed.
func scores(out string) map[string]string {
	got := map[string]string{}
	for _, m := range score.FindAllStringSubmatch(out, -1) {
		got[m[2]] = m[1]
	}

	return got
}
