package repotest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fwilkerson/practices/capture"
	"github.com/fwilkerson/practices/claim"
)

// shownTest is the root test of a module that calls Shown.
const shownTest = "package shop\n\nimport (\n\t\"testing\"\n\n\t\"" + practicesModule + "/repotest\"\n)\n\n" +
	"func TestShown(t *testing.T) { repotest.Shown(t, nil) }\n"

// recorder is a testing.TB that keeps each failure, for a test of what a check reports.
type recorder struct {
	testing.TB

	lines []string
}

// TestBrokenModule runs the two checks that go list reads the module for, on a go.mod that go refuses.
func TestBrokenModule(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, ".", "go.mod", "modul example.com/shop\n")
	got := failures(func(t testing.TB) { Outside(t, nil) })
	got = append(got, failures(func(t testing.TB) { Shown(t, nil) })...)
	if len(got) != 2 {
		t.Errorf("Outside and Shown reported %q, want a problem each", got)
	}

	capture.Text(t, "a go.mod that go refuses", strings.Join(got, "\n"))
}

// TestCachedPass runs a module's root test before and after an edit that go tool health would find. go test must not
// answer the second run from its cache.
func TestCachedPass(t *testing.T) {
	root := newModule(t)
	write(t, root, "style_test.go", "package shop\n\nimport (\n\t\"testing\"\n\n"+
		"\t\""+practicesModule+"/repotest\"\n)\n\n"+
		"func TestHealth(t *testing.T) { repotest.Health(t, nil) }\n")
	write(t, root, "order/order.go", "package order\n\nfunc Total(a int) int { return a }\n")
	// go test caches no result that read a file changed in the last two seconds.
	hourAgo := time.Now().Add(-time.Hour)
	claim.Must(t, filepath.WalkDir(root, func(path string, _ fs.DirEntry, _ error) error {
		return os.Chtimes(path, hourAgo, hourAgo)
	}))

	goTest := func() (string, error) {
		cmd := exec.Command("go", "test", ".")
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	for range 2 {
		if out, err := goTest(); err != nil {
			t.Fatalf("go test on clean code: %v\n%s", err, out)
		}
	}

	write(t, root, "order/order.go",
		"package order\n\nfunc Total(a, b, c, d, e int) int { return a + b + c + d + e }\n")
	if out, err := goTest(); err == nil {
		t.Errorf("go test passed after an edit that Health refuses:\n%s", out)
	}
}

// TestFailOnOutput runs failOnOutput with a stand-in for the go command, a script that prints what a tool would.
func TestFailOnOutput(t *testing.T) {
	for name, tc := range map[string]struct {
		script, want string
	}{
		"nothing found":     {script: "exit 0"},
		"a first download":  {script: "echo 'go: downloading x v1.0.0' >&2"},
		"a finding, exit 0": {script: "echo 'a.go:3: unreachable func: f'", want: "unreachable func: f\nDelete it."},
		"a finding, exit 1": {script: "echo 'a.go:3: y is unused'; exit 1", want: "y is unused\nDelete it."},
		"a tool that fails": {script: "echo 'cannot load x' >&2; exit 1", want: "exit status 1\ncannot load x"},
		"a missing tool":    {script: "echo 'go: no such tool' >&2; exit 2", want: "Run go get -tool example.com/x"},
	} {
		t.Run(name, func(t *testing.T) {
			fakeGo(t, tc.script)
			said := strings.Join(failures(func(t testing.TB) { failOnOutput(t, "Delete it.", "example.com/x") }), "\n")
			if !claim.Holds(strings.Contains(said, tc.want), (said == "") == (tc.want == "")) {
				t.Errorf("failOnOutput reported %q, want %q", said, tc.want)
			}
		})
	}
}

// TestGuide runs Guide on a missing copy, then on a copy that differs.
func TestGuide(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, state := range []string{"a missing copy", "a copy that differs"} {
		got := failures(func(t testing.TB) {
			Guide(t, "docs/guide.md")
		})
		if len(got) != 1 {
			t.Errorf("%s: Guide reported %q, want one problem", state, got)
		}

		capture.Text(t, state, strings.Join(got, "\n"))
		write(t, ".", "docs/guide.md", "# Guide\n")
	}
}

// TestHealthRise holds that Health asks to raise a held score where the file now scores higher.
func TestHealthRise(t *testing.T) {
	fakeGo(t, "echo ' 9  order.go'; exit 1")
	got := strings.Join(failures(func(t testing.TB) { Health(t, map[string]string{"order.go": "8"}) }), "\n")
	if !claim.Holds(!strings.Contains(got, "Never raise"), strings.Contains(got, "score rose, raise it in held")) {
		t.Errorf("Health reported %q, want it to ask for a higher held score", got)
	}

	capture.Text(t, "a held file that scores higher than before", got)
}

// TestModernStderr holds that what go fix prints to standard error is no finding, and is shown when go fix fails.
func TestModernStderr(t *testing.T) {
	for script, want := range map[string]string{
		"echo 'go: downloading x v1.0.0' >&2": "",
		"echo 'cannot load x' >&2; exit 1":    "exit status 1\ncannot load x",
	} {
		fakeGo(t, script)
		said := strings.Join(failures(Modern), "\n")
		if !claim.Holds(strings.Contains(said, want), (said == "") == (want == "")) {
			t.Errorf("%s: Modern reported %q, want %q", script, said, want)
		}
	}
}

// TestScores reads what go tool health prints: each failure, then the score of each file under 10.
func TestScores(t *testing.T) {
	out := "a/b.go:12: f's cognitive complexity is 17\n 9  a/b.go\n 7  c.go\n"
	want := map[string]string{"a/b.go": "9", "c.go": "7"}
	if diff := claim.Diff(want, scores(out)); diff != "" {
		t.Errorf("scores differ (-want +got):\n%s", diff)
	}
}

// TestShownDoc holds that the doc of Shown leaves a deleted subtest's capture to the developer.
func TestShownDoc(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "shown.go", nil, parser.ParseComments)
	claim.Must(t, err)
	shown, _ := f.Scope.Lookup("Shown").Decl.(*ast.FuncDecl)
	doc := onOneLine(shown.Doc.Text())
	for _, want := range []string{"subtest", "not report", "by hand", "counts? as shown"} {
		if !regexp.MustCompile(want).MatchString(doc) {
			t.Errorf("the doc of Shown lacks %q. Say that the capture of a deleted subtest is not reported, and to "+
				"delete that file by hand, since its messages still count as shown. The doc:\n%s", want, doc)
		}
	}

	if old := "whose test or subtest"; strings.Contains(doc, old) {
		t.Errorf("the doc of Shown still says %q, want it to promise a report for a top-level test alone", old)
	}
}

// TestShownGoneSubtest holds that Shown does not report the capture of a subtest that is gone, nor those that the
// module's own go test wrote. A run of one subtest then keeps each capture.
func TestShownGoneSubtest(t *testing.T) {
	t.Chdir(newModule(t))
	write(t, ".", "order/order_test.go", `package order

import (
	"fmt"
	"testing"

	"github.com/fwilkerson/practices/capture"
)

func TestCart(t *testing.T) {
	for _, tc := range []struct{ name string }{{"an empty cart"}, {"a user's cart"}} {
		t.Run(tc.name, func(t *testing.T) { capture.Text(t, "a state", "Hi") })
	}

	t.Run("pickup", func(t *testing.T) {
		t.Run("a late order", func(t *testing.T) { capture.Text(t, "a state", "Hi") })
	})
}

func TestCount(t *testing.T) {
	for n := range 2 {
		t.Run(fmt.Sprintf("%d items", n), func(t *testing.T) { capture.Text(t, "a state", "Hi") })
	}
}
`)
	goTest := func(pattern string) {
		t.Helper()
		if out, err := exec.Command("go", "test", "-run", pattern, "./order").CombinedOutput(); err != nil {
			t.Fatalf("go test -run %s ./order: %v\n%s", pattern, err, out)
		}
	}

	goTest(".")
	const gone = "order/testdata/shown/TestCart/gone.txtar"
	write(t, ".", gone, "TestCart/gone shows each state below.\n-- a state --\nHi\n")
	all := captures(t)
	goTest("TestCart/an_empty_cart")
	if diff := claim.Diff(all, captures(t)); diff != "" {
		t.Errorf("a run of one subtest changed the captures (-before +after):\n%s", diff)
	}

	if got := failures(func(t testing.TB) { Shown(t, nil) }); len(got) > 0 {
		t.Errorf("Shown reported %q, want nothing while TestCart and TestCount exist", got)
	}
}

// TestShownKeepsFlags holds that Shown finds a test that only a flag of go test builds, with that flag or without. It
// then reports the capture of a test that is gone, and none of the tagged test's subtests.
func TestShownKeepsFlags(t *testing.T) {
	t.Chdir(newModule(t))
	write(t, ".", "style_test.go", shownTest)
	write(t, ".", "order/tag_test.go", "//go:build integration\n\npackage order\n\nimport \"testing\"\n\n"+
		"func TestTag(t *testing.T) { t.Run(\"live\", func(t *testing.T) {}) }\n")
	const gone, kept = "order/testdata/shown/TestGone/live.txtar", "order/testdata/shown/TestTag/gone.txtar"
	write(t, ".", gone, "TestGone/live shows each state below.\n-- a state --\nHi\n")
	write(t, ".", kept, "TestTag/gone shows each state below.\n-- a state --\nHi\n")
	for _, tags := range []string{"", "integration"} {
		out, err := exec.Command("go", "test", "-count=1", "-tags", tags, ".").CombinedOutput()
		if !claim.Holds(err != nil, strings.Contains(string(out), gone), !strings.Contains(string(out), kept)) {
			t.Errorf("go test -tags %q . = %v\n%s\nwant a failure that names %s, and not %s",
				tags, err, out, gone, kept)
		}
	}
}

// TestShownLeftOutSubtest holds that Shown does not report the capture of a subtest that only another system runs.
func TestShownLeftOutSubtest(t *testing.T) {
	t.Chdir(newModule(t))
	write(t, ".", "order/os_test.go", `package order

import (
	"runtime"
	"testing"
)

func TestOS(t *testing.T) {
	for _, goos := range []string{"linux", "darwin", "windows"} {
		if goos != runtime.GOOS {
			continue
		}

		t.Run(goos, func(t *testing.T) {})
	}
}
`)
	for _, goos := range []string{"linux", "darwin", "windows"} {
		write(t, ".", "order/testdata/shown/TestOS/"+goos+".txtar",
			"TestOS/"+goos+" shows each state below.\n-- a state --\nHi\n")
	}

	if got := failures(func(t testing.TB) { Shown(t, nil) }); len(got) > 0 {
		t.Errorf("Shown reported %q, want nothing while TestOS exists", got)
	}
}

// TestShownReports runs Shown on a module that holds a message no capture holds, and two captures whose test is gone.
func TestShownReports(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/shop\n\ngo 1.27\n")
	write(t, root, "shop.go", "package shop\n\nimport \"fmt\"\n\n// Refund refunds.\n"+
		"func Refund(id int) error { return fmt.Errorf(\"no order %d\", id) }\n")
	write(t, root, "testdata/shown/TestGone.txtar", "TestGone shows each state below.\n-- a state --\nHi\n")
	write(t, root, "testdata/shown/TestGone/a_case.txtar",
		"TestGone/a_case shows each state below.\n-- a state --\nHi\n")
	t.Chdir(root)

	got := failures(func(t testing.TB) { Shown(t, nil) })
	if len(got) != 3 {
		t.Errorf("Shown reported %q, want two stale captures and a message", got)
	}

	capture.Text(t, "two stale captures, and a message no capture holds", strings.Join(got, "\n"))
}

// TestShownRunsNoTest holds that Shown starts no second run of a test. go test ./... runs the test at the same time,
// and the two could clash over a port or a file.
func TestShownRunsNoTest(t *testing.T) {
	t.Chdir(newModule(t))
	write(t, ".", "style_test.go", shownTest)
	write(t, ".", "order/order_test.go", `package order

import (
	"os"
	"testing"

	"github.com/fwilkerson/practices/capture"
)

func TestPort(t *testing.T) {
	f, err := os.OpenFile("runs", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}

	defer f.Close()
	if _, err := f.WriteString("run\n"); err != nil {
		t.Fatal(err)
	}

	t.Run("a case", func(t *testing.T) { capture.Text(t, "a state", "Hi") })
}
`)
	// The first run writes the capture, so that Shown has one to judge in the second.
	out, err := exec.Command("go", "test", "-count=1", "./order").CombinedOutput()
	if err != nil {
		t.Fatalf("go test ./order: %v\n%s", err, out)
	}

	claim.Must(t, os.Remove("order/runs"))
	out, err = exec.Command("go", "test", "-count=1", "./...").CombinedOutput()
	if err != nil {
		t.Errorf("go test ./...: %v\n%s", err, out)
	}

	runs, err := os.ReadFile("order/runs")
	claim.Must(t, err)
	if string(runs) != "run\n" {
		t.Errorf("go test ./... ran TestPort %d times, want once", strings.Count(string(runs), "run\n"))
	}
}

// TestShownZero holds that a held count of 0 passes, since the file then has no message that a capture lacks.
func TestShownZero(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, ".", "shop.go", "package shop\n")
	if got := failures(func(t testing.TB) { Shown(t, map[string]int{"shop.go": 0}) }); len(got) > 0 {
		t.Errorf("Shown reported %q, want nothing", got)
	}
}

// TestStyleRoot holds that Style takes /README.md from the root of the repository, as Links and Names do.
func TestStyleRoot(t *testing.T) {
	fakeGo(t, "echo \"$@\"; exit 1")
	t.Chdir(t.TempDir())
	write(t, ".", "README.md", "# Shop\n")
	got := strings.Join(failures(func(t testing.TB) { Style(t, "/README.md") }), "\n")
	if !claim.Holds(!strings.Contains(got, "matches no file"), strings.Contains(got, "/cmd/style -l . README.md\n")) {
		t.Errorf("Style reported %q, want it to run go tool style on README.md", got)
	}
}

// TestToolChecks runs each check that runs the go command, with a stand-in for it that prints what the tool would.
func TestToolChecks(t *testing.T) {
	held := func(t testing.TB) { Health(t, nil) }
	style := func(t testing.TB) { Style(t, "no-such-*.md") }
	for _, tc := range []struct {
		state, script string
		check         func(testing.TB)
	}{
		{"go tool style finds a problem", "echo 'order.go:16: the line breaks this rule: a blank line follows a closing brace'; exit 1",
			style},
		{"go fix would change the code", "echo '-for i := 0; i < 3; i++ {'; echo '+for i := range 3 {'; exit 1", Modern},
		{"go fix cannot load the code", "echo 'order.go:3:1: expected declaration' >&2; exit 1", Modern},
		{"a file scores under 10", "echo 'order.go:11: Total takes 5 parameters, over 4'; echo ' 9  order.go'; exit 1",
			held},
		{"go tool health cannot run", "echo 'health: order.go:3:1: expected declaration' >&2; exit 1", held},
		{"go.mod names no health", `echo "go: no such tool \"$2\"" >&2; exit 2`, held},
		{"go.mod names no style", `echo "go: no such tool \"$2\"" >&2; exit 2`, func(t testing.TB) { Style(t) }},
		{"deadcode finds a func", "echo 'order.go:3:6: unreachable func: total'", Dead},
		{"go.mod names no deadcode", `echo "go: no such tool \"$2\"" >&2; exit 2`, Dead},
		{"unparam finds a parameter", "echo 'order.go:3:12: total - staff is unused'; exit 1", Params},
		{"go.mod names no unparam", `echo "go: no such tool \"$2\"" >&2; exit 2`, Params},
	} {
		fakeGo(t, tc.script)
		got := failures(tc.check)
		if len(got) == 0 {
			t.Errorf("%s: the check reported nothing", tc.state)
		}

		capture.Text(t, tc.state, strings.Join(got, "\n"))
	}
}

func (r *recorder) Error(args ...any) { r.lines = append(r.lines, fmt.Sprint(args...)) }

func (r *recorder) Errorf(format string, args ...any) { r.Error(fmt.Sprintf(format, args...)) }

func (r *recorder) Fatal(args ...any) {
	r.Error(args...)
	runtime.Goexit()
}

func (r *recorder) Fatalf(format string, args ...any) { r.Fatal(fmt.Sprintf(format, args...)) }

func (*recorder) Helper() {}

// captures returns the content of each capture of the package order, by path.
func captures(t *testing.T) map[string]string {
	t.Helper()
	got := map[string]string{}
	claim.Must(t, filepath.WalkDir("order/testdata/shown", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		body, err := os.ReadFile(path)
		got[filepath.ToSlash(path)] = string(body)
		return err
	}))

	return got
}

// failures returns what check reports. It runs check in a goroutine of its own, which Fatal ends.
func failures(check func(testing.TB)) []string {
	var r recorder
	var wg sync.WaitGroup
	wg.Go(func() { check(&r) })
	wg.Wait()
	return r.lines
}

// fakeGo puts a shell script in place of the go command until t ends.
func fakeGo(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	write(t, bin, "go", "#!/bin/sh\n"+script+"\n")
	claim.Must(t, os.Chmod(filepath.Join(bin, "go"), 0o755))
	t.Setenv("PATH", bin)
}

// newModule returns the directory of a new module that requires this one. Until t ends, the go command can run there.
func newModule(t *testing.T) string {
	t.Helper()
	practices, err := filepath.Abs("..")
	claim.Must(t, err)
	sum, err := os.ReadFile("../go.sum")
	claim.Must(t, err)
	root := t.TempDir()
	write(t, root, "go.sum", string(sum))
	write(t, root, "go.mod", "module example.com/shop\n\ngo 1.27.2\n\n"+
		"require "+practicesModule+" v0.0.0\n\nreplace "+practicesModule+" => "+practices+"\n\n"+
		"tool "+practicesModule+"/cmd/health\n")
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOWORK", "off")
	return root
}

// write writes body to the file at path under root, and makes the directories above it.
func write(t *testing.T, root, path, body string) {
	t.Helper()
	path = filepath.Join(root, path)
	claim.Must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	claim.Must(t, os.WriteFile(path, []byte(body), 0o644))
}
