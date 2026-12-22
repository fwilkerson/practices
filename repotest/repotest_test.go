package repotest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/capture"
	"github.com/fwilkerson/practices/claim"
)

// TestCopies runs Guide and ProseAgent on a missing copy, then on a copy that differs.
func TestCopies(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, state := range []string{"a missing copy", "a copy that differs"} {
		var got recorder
		Guide(&got, "docs/guide.md")
		ProseAgent(&got)
		if len(got.lines) != 2 {
			t.Errorf("%s: Guide and ProseAgent reported %q, want a problem each", state, got.lines)
		}

		capture.Text(t, state, strings.Join(got.lines, "\n"))
		write(t, ".", "docs/guide.md", "# Guide\n")
		write(t, ".", ".claude/agents/prose.md", "# Prose\n")
	}
}

// TestListed runs listed with a stand-in for the go command, a script that prints what a tool would.
func TestListed(t *testing.T) {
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
			bin := t.TempDir()
			write(t, bin, "go", "#!/bin/sh\n"+tc.script+"\n")
			claim.Must(t, os.Chmod(filepath.Join(bin, "go"), 0o755))
			t.Setenv("PATH", bin)

			var got recorder
			listed(&got, "Delete it.", "example.com/x")

			said := strings.Join(got.lines, "\n")
			if !claim.Holds(strings.Contains(said, tc.want), (said == "") == (tc.want == "")) {
				t.Errorf("listed reported %q, want %q", said, tc.want)
			}
		})
	}
}

// TestShownReports runs Shown on a module that holds a message no capture holds, and a capture whose test is gone.
func TestShownReports(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/shop\n\ngo 1.27\n")
	write(t, root, "shop.go", "package shop\n\nimport \"fmt\"\n\n// Refund refunds.\n"+
		"func Refund(id int) error { return fmt.Errorf(\"no order %d\", id) }\n")
	write(t, root, "testdata/shown/TestGone.txtar", "TestGone shows each state below.\n-- a state --\nHi\n")
	t.Chdir(root)

	var got recorder
	Shown(&got, nil)
	if len(got.lines) != 2 {
		t.Errorf("Shown reported %q, want a stale capture and a message", got.lines)
	}

	capture.Text(t, "a stale capture, and a message no capture holds", strings.Join(got.lines, "\n"))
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
		{"go fix would change the code", "echo '-for i := 0; i < 3; i++ {'; echo '+for i := range 3 {'", Modern},
		{"a file scores under 10", "echo 'order.go:11: Total takes 5 parameters, over 4'; echo ' 9  order.go'; exit 1",
			held},
		{"go tool health cannot run", "echo 'go: no such tool health' >&2; exit 2", held},
		{"deadcode finds a func", "echo 'order.go:3:6: unreachable func: total'", Dead},
		{"go.mod names no deadcode", "echo 'go: no such tool' >&2; exit 2", Dead},
		{"unparam finds a parameter", "echo 'order.go:3:12: total - staff is unused'; exit 1", Params},
		{"go.mod names no unparam", "echo 'go: no such tool' >&2; exit 2", Params},
	} {
		bin := t.TempDir()
		write(t, bin, "go", "#!/bin/sh\n"+tc.script+"\n")
		claim.Must(t, os.Chmod(filepath.Join(bin, "go"), 0o755))
		t.Setenv("PATH", bin)

		var got recorder
		tc.check(&got)
		if len(got.lines) == 0 {
			t.Errorf("%s: the check reported nothing", tc.state)
		}

		capture.Text(t, tc.state, strings.Join(got.lines, "\n"))
	}
}

func (r *recorder) Errorf(format string, args ...any) { r.Error(fmt.Sprintf(format, args...)) }
