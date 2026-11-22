package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/claim"
)

// repos are the checkouts a test works in: a project, its worktree beside it, and another module's checkout. check
// is a project's own check, which lists each path it gets. call names the test's tool call, so tests that run in
// parallel keep apart the snapshots they save.
type repos struct{ project, worktree, other, check, call string }

const (
	clean = "package shop\n\n// Total is the sum.\nfunc Total() int { return 1 }\n"
	added = clean + "\n// Tax is the tax.\nfunc Tax() int { return 0 }\n"
	// noBlank breaks a rule that go tool style fixes: a blank line follows a closing brace.
	noBlank = "package shop\n\nfunc Total() int {\n\tif true {\n\t\treturn 1\n\t}\n\treturn 2\n}\n"
)

const longLine = ":3: a sentence in this comment has more than 20 words"

var tooLong = "package shop\n\n// Total is " + strings.Repeat("a ", 20) + "sum.\nfunc Total() int { return 1 }\n"

// hookCase is a hook's input, given a change made before the call, and the report it returns. given runs before
// the call, and change during it. checks says whether the project has its own check. want is a part of the
// report, or "" for no report.
type hookCase struct {
	given  func(t *testing.T, r repos)
	in     func(r repos) input
	change func(t *testing.T, r repos)
	checks bool
	want   string
}

func TestAfterCall(t *testing.T) {
	for name, tc := range map[string]hookCase{
		"an edit's long comment": {
			in:     edit("PostToolUse"),
			change: write("order.go", tooLong),
			want:   "order.go" + longLine,
		},
		"a failed call's long comment": {
			in:     edit("PostToolUseFailure"),
			change: write("order.go", tooLong),
			want:   "order.go" + longLine,
		},
		"a rule go tool style fixes waits for the stop": {
			in:     edit("PostToolUse"),
			change: write("order.go", noBlank),
		},
		"a file the call left alone": {
			given: write("old.go", tooLong),
			in:    shell(func(r repos) string { return r.project }, "go vet ./..."),
		},
		"a command that enters a worktree": {
			in:     shell(func(r repos) string { return r.project }, "cd ../wt && python3 fix.py"),
			change: func(t *testing.T, r repos) { put(t, filepath.Join(r.worktree, "order.go"), tooLong) },
			want:   filepath.Join("wt", "order.go") + longLine,
		},
		"a change the call commits": {
			in: shell(func(r repos) string { return r.project }, "sed -i '' s/sum/long/ order.go && git commit -am x"),
			change: func(t *testing.T, r repos) {
				put(t, filepath.Join(r.project, "order.go"), tooLong)
				gitIn(t, r.project, "commit", "-qam", "long")
			},
			want: "order.go" + longLine,
		},
		"a file of another module": {
			in: func(r repos) input {
				return input{Event: "PostToolUse", Call: r.call, Dir: r.project,
					Tool: tool{File: filepath.Join(r.other, "x.go")}}
			},
			change: func(t *testing.T, r repos) { put(t, filepath.Join(r.other, "x.go"), tooLong) },
		},
		"a project's own check gets each changed file": {
			in:     edit("PostToolUse"),
			change: write("order.go", added),
			checks: true,
			want:   "order.go: checked",
		},
	} {
		t.Run(name, func(t *testing.T) { tc.run(t) })
	}
}

func TestAtStop(t *testing.T) {
	for name, tc := range map[string]hookCase{
		"a stop in a clean repository": {
			in: stop(false),
		},
		"a stop holds back for a rule go tool style fixes": {
			given: write("order.go", noBlank),
			in:    stop(false),
			want:  "go tool style . fixes the formatting and the blank lines:\norder.go:7: a blank line follows",
		},
		"a stop held back once goes ahead": {
			given: write("order.go", noBlank),
			in:    stop(true),
		},
		"a project's own check at a stop": {
			in:     stop(false),
			checks: true,
			want:   ".: checked",
		},
	} {
		t.Run(name, func(t *testing.T) { tc.run(t) })
	}
}

// run sets up fresh checkouts, runs the hook as Claude Code would around a tool call, and checks its report. A Stop
// event has no call around it.
func (tc hookCase) run(t *testing.T) {
	t.Parallel()
	r := setUp(t)
	if tc.given != nil {
		tc.given(t, r)
	}

	var checks []string
	if tc.checks {
		checks = []string{"sh " + r.check}
	}

	in := tc.in(r)
	if in.Event != "Stop" {
		pre := in
		pre.Event = "PreToolUse"
		_, err := run(pre, r.project, checks)
		claim.Must(t, err)
	}

	if tc.change != nil {
		tc.change(t, r)
	}

	got, err := run(in, r.project, checks)
	claim.Must(t, err)
	switch {
	case tc.want == "" && got != "":
		t.Errorf("got %q, want no report", got)
	case !strings.Contains(got, tc.want):
		t.Errorf("got %q, want %q", got, tc.want)
	}
}

// tool is the type of input's Tool field.
type tool = struct {
	File    string `json:"file_path"`
	Command string `json:"command"`
	Code    string `json:"code"`
}

func edit(event string) func(r repos) input {
	return func(r repos) input {
		return input{Event: event, Call: r.call, Dir: r.project, Tool: tool{File: filepath.Join(r.project, "order.go")}}
	}
}

func shell(dir func(r repos) string, command string) func(r repos) input {
	return func(r repos) input {
		return input{Event: "PostToolUse", Call: r.call, Dir: dir(r), Tool: tool{Command: command}}
	}
}

func stop(heldBack bool) func(r repos) input {
	return func(r repos) input { return input{Event: "Stop", Dir: r.project, HeldBack: heldBack} }
}

func write(name, src string) func(t *testing.T, r repos) {
	return func(t *testing.T, r repos) { put(t, filepath.Join(r.project, name), src) }
}

// setUp makes the checkouts in a fresh directory, each with one commit.
func setUp(t *testing.T) repos {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	claim.Must(t, err)
	r := repos{
		project: filepath.Join(dir, "shop"), worktree: filepath.Join(dir, "wt"),
		other: filepath.Join(dir, "other"), check: filepath.Join(dir, "check.sh"), call: filepath.Base(filepath.Dir(dir)),
	}
	commit(t, r.project, "module example.com/shop\n", clean)
	commit(t, r.other, "module example.com/other\n", "package other\n")
	gitIn(t, r.project, "worktree", "add", "-q", "--detach", r.worktree)
	put(t, r.check, "echo \"$*: checked\"\nexit 1\n")
	return r
}

// commit makes a git repository at dir whose one commit holds a go.mod and an order.go.
func commit(t *testing.T, dir, mod, src string) {
	put(t, filepath.Join(dir, "go.mod"), mod)
	put(t, filepath.Join(dir, "order.go"), src)
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "first")
}

func put(t *testing.T, path, src string) {
	claim.Must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	claim.Must(t, os.WriteFile(path, []byte(src), 0o644))
}

// gitIn runs git in dir, apart from the developer's settings, which could sign a commit or name a hook.
func gitIn(t *testing.T, dir string, args ...string) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=t",
		"GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
