// Command agentcheck tells a coding agent which rules its last tool call broke, before the agent writes more.
// Claude Code runs it as a hook, before and after each tool call that can change a file:
//
//	$ echo '{"hook_event_name": "PreToolUse", "tool_use_id": "t1", "cwd": "/src/shop"}' | go tool agentcheck
//	$ echo '{"hook_event_name": "PostToolUse", "tool_use_id": "t1", "cwd": "/src/shop"}' | go tool agentcheck
//	order/order.go:10: a sentence in this comment has more than 25 words. Reword it, and split it only between ideas.
//
// Before a call, it saves a checksum of each Go file that differs from HEAD, in each checkout within reach. After
// the call, it checks each Go file whose checksum changed, by the rules of go tool style. So it checks an edit that
// a shell command made too. It leaves out the problems that go tool style fixes, for the check at a stop. It leaves
// out a generated file, as go tool style does. It also names each comment that smells in a file the call changed,
// unless the last commit holds that comment. go tool prose's doc says what a smell is. A smell holds back no stop.
//
// A call reaches the checkout of the file it names and of its working directory. Its command also reaches each
// directory it enters with cd or -C. A checkout counts when its go.mod names the module that agentcheck runs in. A
// change the call commits counts too, since agentcheck compares each file with HEAD from before the call.
//
// When a session would stop, it checks each Go file of the repository, and reports every problem. A stop that
// Claude Code already held back goes ahead, so an unmeetable rule never keeps the agent running.
//
// Each argument after -- is a project's own check, a command line that agentcheck runs in the checkout. After a
// call, the check gets the paths of the changed files; at a stop, it gets a dot. A check lists what is wrong,
// changes nothing, and exits non-zero when it lists something:
//
//	go tool agentcheck -- 'go tool layout -l'
//
// agentcheck exits 2 when it reports a problem, and Claude Code shows the agent what it printed. It keeps a call's
// checksums in a file in $TMPDIR until the call ends. repotest.AgentCheck holds .claude/settings.json to the entries
// that run it.
//
// An agent or a developer runs the same command by hand, to check a fix before the next hook does:
//
//	$ go tool agentcheck -- 'go tool layout -l'
//	order/order.go:10: a sentence in this comment has more than 25 words. Reword it, and split it only between ideas.
//
// By hand, agentcheck reads no event. It checks the module of the working directory as at a stop, and exits 1 when
// it reports a problem. Claude Code sets CLAUDE_PROJECT_DIR for a hook's command and for no other command. So
// agentcheck waits for an event on standard input only while that variable is set.
package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"log"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/fwilkerson/practices/internal/smell"
	"github.com/fwilkerson/practices/internal/style"
)

// input is the part of a Claude Code hook's input that agentcheck reads.
type input struct {
	Event    string `json:"hook_event_name"`
	Call     string `json:"tool_use_id"`
	Dir      string `json:"cwd"`
	HeldBack bool   `json:"stop_hook_active"`
	Tool     struct {
		File    string `json:"file_path"`
		Command string `json:"command"`
		Code    string `json:"code"`
	} `json:"tool_input"`
}

// snapshot is what agentcheck saves before a call. Heads maps each checkout the call reaches to its HEAD commit, or
// to "" before the first commit. Sums maps the path of each Go file that differs from that commit to its checksum.
type snapshot struct {
	Heads map[string]string
	Sums  map[string]string
}

// hookEnv names the variable that Claude Code sets for a hook's command, and for no other command it runs.
const hookEnv = "CLAUDE_PROJECT_DIR"

func main() {
	log.SetFlags(0)
	flag.Parse()
	hooked := os.Getenv(hookEnv) != ""
	in, err := event(hooked, os.Stdin)
	if err != nil {
		log.Fatal(err)
	}

	// git prints a checkout's root with its symbolic links resolved, so the project's path must match.
	project, err := os.Getwd()
	if err == nil {
		project, err = filepath.EvalSymlinks(project)
	}

	if err != nil {
		log.Fatal(err)
	}

	// A hook's command enters the project first. By hand, the working directory may be any directory of the module.
	failed := 2
	if !hooked {
		project, failed = moduleRoot(project), 1
	}

	report, err := run(in, project, flag.Args())
	if err != nil {
		log.Fatal(err)
	}

	if report != "" {
		fmt.Fprint(os.Stderr, report)
		os.Exit(failed)
	}
}

// event returns the event that Claude Code wrote to stdin for a hook. By hand, when hooked is false, nothing writes
// an event, and stdin may stay open. So event reads nothing then, and returns a stop, which checks the repository.
func event(hooked bool, stdin io.Reader) (input, error) {
	in := input{Event: "Stop"}
	if hooked {
		in = input{}
		if err := json.NewDecoder(stdin).Decode(&in); err != nil {
			return input{}, fmt.Errorf("reading the hook's event from standard input: %w", err)
		}
	}

	return in, nil
}

// moduleRoot returns dir, or its nearest parent that holds a go.mod. It returns dir when none does.
func moduleRoot(dir string) string {
	for root := dir; ; root = filepath.Dir(root) {
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
			return root
		}

		if filepath.Dir(root) == root {
			return dir
		}
	}
}

// run serves the hook event that in names, for the module at project. checks lists the project's own checks. It
// returns what the agent must fix, or "" when nothing.
func run(in input, project string, checks []string) (string, error) {
	switch in.Event {
	case "PreToolUse":
		return "", save(in, project)
	case "PostToolUse", "PostToolUseFailure":
		return after(in, project, checks)
	case "Stop":
		if in.HeldBack {
			return "", nil
		}

		return atStop(project, checks)
	}

	return "", nil
}

// save writes the snapshot of each checkout of project's module that the call in reaches.
func save(in input, project string) error {
	module, err := modulePath(project)
	if err != nil {
		return err
	}

	snap := snapshot{Heads: map[string]string{}, Sums: map[string]string{}}
	for _, top := range reach(in) {
		if m, _ := modulePath(top); m != module {
			continue
		}

		head := git(top, "rev-parse", "--verify", "-q", "HEAD")
		files, err := changed(top, head)
		if err != nil {
			return err
		}

		snap.Heads[top] = head
		for _, f := range files {
			snap.Sums[f] = checksum(f)
		}
	}

	data, err := json.Marshal(snap)
	if err != nil {
		return err
	}

	return os.WriteFile(statePath(in.Call), data, 0o600)
}

// after reports the problems in each Go file whose checksum the call in changed, then removes the call's snapshot.
func after(in input, project string, checks []string) (string, error) {
	path := statePath(in.Call)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}

	var snap snapshot
	err = errors.Join(err, json.Unmarshal(data, &snap), os.Remove(path))
	if err != nil {
		return "", err
	}

	var report strings.Builder
	for _, top := range slices.Sorted(maps.Keys(snap.Heads)) {
		touched, err := touched(top, snap)
		if err != nil {
			return "", err
		}

		if err := problems(&report, project, touched, false); err != nil {
			return "", err
		}

		smelt, err := smells(project, top, snap.Heads[top], touched)
		if err != nil {
			return "", err
		}

		report.WriteString(smelt)

		if err := runChecks(&report, top, checks, touched); err != nil {
			return "", err
		}
	}

	return report.String(), nil
}

// touched returns each Go file in checkout top whose checksum differs from the one in snap.
func touched(top string, snap snapshot) ([]string, error) {
	files, err := changed(top, snap.Heads[top])
	return slices.DeleteFunc(files, func(f string) bool {
		sum := checksum(f)
		return sum == "" || sum == snap.Sums[f]
	}), err
}

// atStop reports every problem in the Go files of project, and what each of checks lists there.
func atStop(project string, checks []string) (string, error) {
	var files []string
	err := style.Walk(project, func(path string, _ []byte) error {
		files = append(files, path)
		return nil
	})
	if err != nil {
		return "", err
	}

	var report strings.Builder
	err = errors.Join(problems(&report, project, files, true), runChecks(&report, project, checks, []string{"."}))
	if err != nil || report.Len() == 0 {
		return "", err
	}

	return "Fix these before you end your turn. go tool style . fixes the formatting and the blank lines:\n" +
		report.String(), nil
}

// problems writes a line to report for each problem in files, each named relative to project when it sits there. It
// leaves out a generated file, and the problems that go tool style fixes, unless all is true.
func problems(report *strings.Builder, project string, files []string, all bool) error {
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			return err
		}

		if style.Generated(src) {
			continue
		}

		_, found, err := style.Check(f, src)
		if err != nil {
			return err
		}

		for _, p := range found {
			if all || !p.Fixed {
				fmt.Fprintf(report, "%s:%d: %s\n", shown(project, f), p.Line, p.Msg)
			}
		}
	}

	return nil
}

// smellMsg is the report of a comment that smells. Its verbs are the file, the line and the smells.
const smellMsg = "%s:%d: this comment smells of %s. Read it once as a developer with the code open would, and " +
	"reword each sentence that needs a second read.\n"

// smells returns a line for each comment that smells in files, the Go files that the call changed in checkout top.
// It skips a comment that the file held at commit head, a generated file, and a file that does not parse.
func smells(project, top, head string, files []string) (string, error) {
	var report strings.Builder
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			return "", err
		}

		rel, _ := filepath.Rel(top, f)
		old := commentTexts(git(top, "show", head+":"+filepath.ToSlash(rel)))
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, f, src, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil || style.Generated(src) {
			continue // style.Check reports a file that does not parse.
		}

		for _, g := range parsed.Comments {
			if found := smell.Of(g.Text()); len(found) > 0 && !old[words(g.Text())] {
				line := fset.Position(g.Pos()).Line
				fmt.Fprintf(&report, smellMsg, shown(project, f), line, strings.Join(found, ", "))
			}
		}
	}

	return report.String(), nil
}

// commentTexts returns the set of the comments of src, a Go file, each with every run of space made one space. The
// set is empty when src does not parse, as when the file is new since head.
func commentTexts(src string) map[string]bool {
	texts := map[string]bool{}
	f, err := parser.ParseFile(token.NewFileSet(), "", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return texts
	}

	for _, g := range f.Comments {
		texts[words(g.Text())] = true
	}

	return texts
}

// words returns s with each run of space made one space.
func words(s string) string { return strings.Join(strings.Fields(s), " ") }

// runChecks runs each of checks in dir on paths, and writes to report what a failing check printed. Each path is
// named relative to dir. It runs nothing when paths is empty.
func runChecks(report *strings.Builder, dir string, checks, paths []string) error {
	if len(paths) == 0 {
		return nil
	}

	var args []string
	for _, p := range paths {
		args = append(args, shown(dir, p))
	}

	for _, check := range checks {
		words := strings.Fields(check)
		cmd := exec.Command(words[0], append(words[1:], args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if _, failed := errors.AsType[*exec.ExitError](err); failed {
			fmt.Fprintf(report, "%s", cmp.Or(string(out), check+": "+err.Error()+"\n"))
		} else if err != nil {
			return fmt.Errorf("%s: %w", check, err)
		}
	}

	return nil
}

// entered matches a directory that a command enters, with cd or a -C flag such as git's.
var entered = regexp.MustCompile(`(?:^|[^\w-])(?:cd|-C)\s+([^\s;&|)]+)`)

// reach returns the root of each git checkout that the call in can change, as the package doc says.
func reach(in input) []string {
	dirs := []string{in.Dir}
	if in.Tool.File != "" {
		dirs = append(dirs, existing(filepath.Dir(absolute(in.Dir, in.Tool.File))))
	}

	for _, m := range entered.FindAllStringSubmatch(in.Tool.Command+"\n"+in.Tool.Code, -1) {
		dirs = append(dirs, absolute(in.Dir, strings.Trim(m[1], `'"`+"`")))
	}

	var tops []string
	for _, d := range dirs {
		if top := git(d, "rev-parse", "--show-toplevel"); top != "" && !slices.Contains(tops, top) {
			tops = append(tops, top)
		}
	}

	return tops
}

// absolute returns path made absolute against dir, with a leading ~ read as the home directory.
func absolute(dir, path string) string {
	if rest, ok := strings.CutPrefix(path, "~"); ok {
		home, _ := os.UserHomeDir()
		path = home + rest
	}

	if filepath.IsAbs(path) {
		return path
	}

	return filepath.Join(dir, path)
}

// existing returns dir, or its nearest parent that exists. A Write call may name a file in a directory it creates.
func existing(dir string) string {
	for {
		if _, err := os.Stat(dir); err == nil || filepath.Dir(dir) == dir {
			return dir
		}

		dir = filepath.Dir(dir)
	}
}

// changed returns the absolute path of each Go file in checkout top that is untracked or differs from head.
// Before the first commit, head is "" and every Go file counts.
func changed(top, head string) ([]string, error) {
	untracked := []string{"ls-files", "-z", "-o", "--exclude-standard", "--", "*.go"}
	differ := []string{"diff", "-z", "--name-only", head, "--", "*.go"}
	if head == "" {
		differ = []string{"ls-files", "-z", "--", "*.go"}
	}

	var files []string
	for _, args := range [][]string{untracked, differ} {
		out, err := exec.Command("git", append([]string{"-C", top}, args...)...).Output()
		if err != nil {
			return nil, fmt.Errorf("git %s in %s: %w", strings.Join(args, " "), top, err)
		}

		for name := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
			if name != "" {
				files = append(files, filepath.Join(top, name))
			}
		}
	}

	slices.Sort(files)
	return slices.Compact(files), nil
}

// git returns what git printed in dir, trimmed, or "" when git failed there.
func git(dir string, args ...string) string {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		return ""
	}

	return strings.TrimSpace(string(out))
}

// modulePath returns the module path that the go.mod in dir declares.
func modulePath(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return "", err
	}

	for line := range strings.Lines(string(data)) {
		if path, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.Trim(strings.TrimSpace(path), `"`), nil
		}
	}

	return "", fmt.Errorf("%s/go.mod declares no module", dir)
}

// checksum returns a checksum of the file at path, or "" when it can't be read, as after its deletion.
func checksum(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}

	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// statePath returns the file that keeps the snapshot of the tool call named call.
func statePath(call string) string {
	return filepath.Join(os.TempDir(), "agentcheck."+filepath.Base(cmp.Or(call, "none"))+".json")
}

// shown returns path relative to dir when it sits under dir, or else path unchanged.
func shown(dir, path string) string {
	rel, err := filepath.Rel(dir, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return path
	}

	return rel
}
