// Package repotest holds a repository to the practices guide, with checks that fail go test. One fails on a link to a
// missing file, and another on a func that nothing calls. Call each check you want from a test at the repository's
// root:
//
//	// held is the score of each file that scores under 10.
//	var held = map[string]string{"internal/feed/feed.go": "9"}
//
//	// unshown counts the messages in each file that no test shows yet.
//	var unshown = map[string]int{"cmd/feed/main.go": 3}
//
//	// outside lists the modules that each package may import.
//	var outside = map[string][]string{"internal/feed": {"github.com/coder/websocket"}}
//
//	func TestContext(t *testing.T) { repotest.Context(t, map[string]int{"CLAUDE.md": 300}) }
//	func TestDead(t *testing.T)    { repotest.Dead(t) }
//	func TestGuide(t *testing.T)   { repotest.Guide(t, "docs/guide.md") }
//	func TestHealth(t *testing.T)  { repotest.Health(t, held) }
//	func TestLinks(t *testing.T)   { repotest.Links(t, "README.md", ".claude/agents/*.md") }
//	func TestModern(t *testing.T)  { repotest.Modern(t) }
//	func TestNames(t *testing.T)   { repotest.Names(t, "README.md", ".claude/agents/*.md") }
//	func TestOutside(t *testing.T) { repotest.Outside(t, outside) }
//	func TestParams(t *testing.T)  { repotest.Params(t) }
//	func TestProse(t *testing.T)   { repotest.ProseAgent(t) }
//	func TestShown(t *testing.T)   { repotest.Shown(t, unshown) }
//	func TestStyle(t *testing.T)   { repotest.Style(t, "README.md", "docs/practices.md") }
//
// A failure says how to fix it, as this one from [Links] does:
//
//	README.md:3: the link to docs/guide.md names no file. Fix the path, or drop the link.
//
// The tests must sit at the root, since each check reads the directory that its test runs in. [Facts] is the
// exception: each package calls it from a test of its own, to check the numbers in the package doc.
//
// Some checks rely on a command that go tool runs, so your go.mod needs a tool line for each:
//
//	tool (
//		github.com/fwilkerson/practices/cmd/health     // Health
//		github.com/fwilkerson/practices/cmd/style      // Style
//		golang.org/x/tools/cmd/deadcode                // Dead
//		mvdan.cc/unparam                               // Params
//	)
package repotest

import (
	"bytes"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/fwilkerson/practices"
	"github.com/fwilkerson/practices/claim"
)

// healthScore finds the score and the path in a line such as " 9  order/order.go".
var healthScore = regexp.MustCompile(`(?m)^ ?(\d+) {2}(.+)$`)

// Dead fails t when no command and no test of your module can reach a func. It runs deadcode, which also lists a func
// that only other modules call. Call such a func from a test or an Example.
func Dead(t testing.TB) {
	t.Helper()
	failOnOutput(t, "Delete each func, or call it from a test.", "golang.org/x/tools/cmd/deadcode", "-test", "./...")
}

// Guide fails t when your copy of the practices guide, at path, differs from the guide in the version that your go.mod
// names. The people and agents who read the copy then follow the same rules as the checks.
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

// Health fails t when a file's score from go tool health differs from its score in held. held lists each
// file that you accept under 10, by the path that go tool health prints:
//
//	repotest.Health(t, map[string]string{"order/order.go": "9"})
//
// A file that is not in held must score 10. Health also fails when a file scores higher than held says.
func Health(t testing.TB, held map[string]string) {
	t.Helper()
	out, err := exec.Command("go", "tool", "health", ".").CombinedOutput()
	got := scores(string(out))
	// The command also exits 1 when a file scores under 10, but then it prints the score.
	if err != nil && len(got) == 0 {
		t.Fatalf("go tool health .: %v\n%s", err, out)
	}

	if !maps.Equal(held, got) {
		t.Errorf("go tool health's scores differ (-held +got):\n%s\n%s\nWhere a score fell, fix the code, "+
			"or bring the rule to the repository's owner, and never lower it in held. Where a score rose, raise it in "+
			"held, or drop the row of a file that is not listed here.", claim.Diff(held, got), out)
	}
}

// Modern fails t when go fix would change your code, such as to write a loop as for i := range 3.
func Modern(t testing.TB) {
	t.Helper()
	var stderr bytes.Buffer
	cmd := exec.Command("go", "fix", "-diff", "./...")
	cmd.Stderr = &stderr
	// go fix prints its progress to standard error, such as "go: downloading x v1.0.0".
	out, err := cmd.Output()
	if err != nil || len(out) > 0 {
		t.Errorf("go fix -diff ./...: %v\n%s%s\nRun go fix ./... to apply the changes.", err, out, &stderr)
	}
}

// Params fails t on a parameter that its func never reads, or that every call gives the same value. It also fails on a
// result that no call reads, or that is always the same value. It runs unparam, which skips an exported func, since
// another module may call it.
func Params(t testing.TB) {
	t.Helper()
	failOnOutput(t, "Drop each parameter or result, or use it.", "mvdan.cc/unparam", "./...")
}

// ProseAgent fails t when .claude/agents/prose.md does not start with the prose agent in the version of the practices
// module that your go.mod names. The prose agent is a Claude Code agent that judges comments and docs. Write your own
// rules for the agent below that text, where ProseAgent does not look.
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

// Style fails t when go tool style finds a problem in your Go files, in your captures, or in docs. A capture is a file
// that package capture writes. Each of docs is the path of a Markdown file or a glob, such as "README.md" or
// ".claude/agents/*.md", and must match a file.
func Style(t testing.TB, docs ...string) {
	t.Helper()
	args := []string{"tool", "style", "-l", "."}
	for _, pattern := range docs {
		found, _ := filepath.Glob(fromRoot(pattern))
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

// failOnOutput runs a tool that prints one line for each finding, and nothing when all is well. fix tells the developer
// how to clear a finding.
func failOnOutput(t testing.TB, fix, tool string, args ...string) {
	t.Helper()
	var findings, stderr bytes.Buffer
	cmd := exec.Command("go", append([]string{"tool", tool}, args...)...)
	cmd.Stdout, cmd.Stderr = &findings, &stderr
	err := cmd.Run()

	switch {
	case strings.Contains(stderr.String(), "no such tool"):
		t.Errorf("%sRun go get -tool %s to add it.", &stderr, tool)
	// deadcode exits 0 even when it finds a func, so err alone would miss the finding.
	case findings.Len() > 0:
		t.Errorf("%s%s", &findings, fix)
	case err != nil:
		t.Errorf("go tool %s: %v\n%s", tool, err, &stderr)
	}
}

// scores maps the path of each file under 10 to its score.
func scores(out string) map[string]string {
	got := map[string]string{}
	for _, m := range healthScore.FindAllStringSubmatch(out, -1) {
		got[m[2]] = m[1]
	}

	return got
}
