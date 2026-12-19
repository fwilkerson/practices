// Command adopt sets a Go module up to be held to the guide. Run it at the module's root:
//
//	$ go run github.com/fwilkerson/practices/cmd/adopt@latest
//	wrote style_test.go
//	wrote arch_test.go
//	wrote README.md
//	wrote docs/practices.md
//	wrote docs/guide.md
//	wrote .claude/agents/prose.md
//	wrote CLAUDE.md
//	wrote .claude/settings.json
//	run go test . at the root, and fix what it finds
//
// It leaves the module with:
//
//   - go.mod: this module, and a tool line for each command that repotest, a hook or a developer runs
//   - style_test.go: a root test that calls each check of repotest but Outside
//   - arch_test.go: a root test that calls repotest.Outside, for the project to add its own rules to
//   - docs/guide.md: the guide, as go tool guide prints it
//   - docs/practices.md: a start for the project's own rules, which add to the guide
//   - .claude/agents/prose.md: an agent that judges each kind of text as its reader, then the project's own rules
//   - CLAUDE.md: a line that tells agents to read the guide, where the module had no such file
//   - .claude/settings.json: the hook entries that run go tool agentcheck
//   - README.md: a title alone, since the root test reads the file
//
// In prose.md, a comment line ends the agent's text, and the project's rules go below it, under "This project". adopt
// writes over what is above that line, and keeps what is below.
//
// After an upgrade of this module, run the adopt of the version that go.mod names:
//
//	$ go run -mod=mod github.com/fwilkerson/practices/cmd/adopt
//
// It writes a file only where that file is missing or behind, and names each one it wrote. It never changes a
// README.md, a CLAUDE.md, a docs/practices.md or an arch_test.go. Where a root test calls repotest, adopt writes no
// root test, and prints each check that no root test calls. Where a CLAUDE.md of the project's own does not name
// docs/guide.md, adopt asks for a line that does. A hook event that runs agentcheck stays as it is. The other settings
// stay too, with their keys sorted. go get raises a go line older than this module's, and go mod tidy tidies the rest.
// In a module that vendors, adopt runs go mod vendor too.
//
// It refuses a directory with no go.mod, and a go.mod that requires another version of this module than adopt's own. It
// refuses settings or a CLAUDE.md it cannot read, and a style_test.go that calls no repotest. It refuses a
// docs/guide.md that is no copy of the guide, and a prose.md that lacks the last line of the agent's text. A refusal
// leaves each file as it was. So does a module that go get cannot fetch, or that go mod tidy cannot load.
//
// It leaves out the tool line of inspect, which needs a licensed GoLand.
package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/fwilkerson/practices"
	"github.com/fwilkerson/practices/internal/agenthook"
)

// module is the import path of this module.
const module = "github.com/fwilkerson/practices"

// toolPaths are the commands that get a tool line. The last two are other modules', which repotest.Dead and
// repotest.Params run. go mod tidy takes each at the version this module's go.mod names.
var toolPaths = []string{
	module + "/cmd/agentcheck",
	module + "/cmd/guide",
	module + "/cmd/health",
	module + "/cmd/prose",
	module + "/cmd/size",
	module + "/cmd/style",
	"golang.org/x/tools/cmd/deadcode",
	"mvdan.cc/unparam",
}

func main() {
	log.SetFlags(0)
	log.SetPrefix("adopt: ")
	if len(os.Args) > 1 {
		log.Fatal("takes no arguments: run it at the root of a Go module")
	}

	if err := (project{root: ".", out: os.Stdout, version: version()}).adopt(); err != nil {
		log.Fatal(err)
	}
}

// project is the Go module at root. Each file that adopt writes there is named on out. version is the version of this
// module that adopt was built from, or "" for a build that names none.
type project struct {
	root    string
	out     io.Writer
	version string
}

// adopt does what the package doc says. Each refusal comes first, then the go commands that may fail, then the writes.
func (p project) adopt() error {
	if _, err := os.Stat(filepath.Join(p.root, "go.mod")); err != nil {
		return fmt.Errorf("run it at the root of a Go module: %w", err)
	}

	tested, err := p.tested()
	if err != nil {
		return err
	}

	if err := cmp.Or(p.otherVersion(), p.ownGuide(), p.ownProse()); err != nil {
		return err
	}

	instructions, err := p.instructions()
	if err != nil {
		return err
	}

	settings, err := p.settings()
	if err != nil {
		return err
	}

	// The second go mod tidy reads the root test, whose import is new.
	steps := []func() error{p.requirements, p.rootTests, p.readme, p.rules, p.tidy, p.guide, p.prose}
	if tested {
		steps = slices.Delete(steps, 1, 2)
	}

	if instructions != nil {
		steps = append(steps, instructions)
	}

	if settings != nil {
		steps = append(steps, func() error { return p.write(settingsFile, settings) })
	}

	steps = append(steps, p.uncalled)
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	fmt.Fprintln(p.out, "run go test . at the root, and fix what it finds")
	return nil
}

// testFile is the root test that adopt writes.
const testFile = "style_test.go"

// tested reports whether a test file at the root calls repotest. It refuses a testFile that calls none.
func (p project) tested() (bool, error) {
	files, err := filepath.Glob(filepath.Join(p.root, "*_test.go"))
	if err != nil {
		return false, err
	}

	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			return false, err
		}

		if bytes.Contains(src, []byte(`"`+module+`/repotest"`)) {
			return true, nil
		}
	}

	if slices.Contains(files, filepath.Join(p.root, testFile)) {
		return false, fmt.Errorf("%s calls no check of repotest: add them, as %s/repotest shows, or rename the file",
			testFile, module)
	}

	return false, nil
}

// archFile is the root test that adopt writes for the project to add its own rules to.
const archFile = "arch_test.go"

// rootTests writes testFile, and archFile where the root has none. Together they call each check of repotest.
func (p project) rootTests() error {
	pkg, err := p.packageName()
	if err != nil {
		return err
	}

	if err := p.write(testFile, fmt.Appendf(nil, testSource, pkg)); err != nil {
		return err
	}

	return p.start(archFile, fmt.Appendf(nil, archSource, pkg))
}

// calls matches the line of a root test that calls a check of repotest, whose name is the first group.
var calls = regexp.MustCompile(`(?m)^func Test.*repotest\.(\w+)\(.*$`)

// uncalled prints the name of each check in testSource and archSource that no root test calls. The doc of repotest
// shows how to call it, with the table that some checks need.
func (p project) uncalled() error {
	files, err := filepath.Glob(filepath.Join(p.root, "*_test.go"))
	if err != nil {
		return err
	}

	var held []byte
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			return err
		}

		held = append(held, src...)
	}

	for _, check := range calls.FindAllStringSubmatch(testSource+archSource, -1) {
		if !bytes.Contains(held, []byte("repotest."+check[1]+"(")) {
			fmt.Fprintf(p.out, "no root test calls repotest.%s: add it as go doc %s/repotest shows\n", check[1], module)
		}
	}

	return nil
}

// archSource is archFile, for a root package of the name that fills its verb.
const archSource = `package %s_test

import (
	"testing"

	"github.com/fwilkerson/practices/repotest"
)

// Add a test here for each rule that the compiler skips, such as which package may import which.

func TestOutside(t *testing.T) { repotest.Outside(t, outside) }

// outside lists the modules that each package may import, by the package's path within this module. A new row is a
// choice to depend on that module, so a comment above it says why.
var outside = map[string][]string{}
`

// testSource is testFile, for a root package of the name that fills its verb.
const testSource = `package %s_test

import (
	"testing"

	"github.com/fwilkerson/practices/repotest"
)

func TestStyle(t *testing.T)  { repotest.Style(t, "README.md", "docs/practices.md") }
func TestModern(t *testing.T) { repotest.Modern(t) }
func TestGuide(t *testing.T)  { repotest.Guide(t, "docs/guide.md") }
func TestProse(t *testing.T)  { repotest.ProseAgent(t) }
func TestNames(t *testing.T)  { repotest.Names(t, "README.md", "docs/practices.md") }
func TestLinks(t *testing.T)  { repotest.Links(t, "README.md", "docs/practices.md") }
func TestHealth(t *testing.T) { repotest.Health(t, held) }
func TestAgent(t *testing.T)  { repotest.AgentCheck(t) }
func TestDead(t *testing.T)   { repotest.Dead(t) }
func TestParams(t *testing.T) { repotest.Params(t) }
func TestShown(t *testing.T)  { repotest.Shown(t, unshown) }

// held is the score of each file under 10. Each stays until its failures are fixed.
var held = map[string]string{}

// unshown is the count of messages in each file that no capture holds. Each stays until a test shows them.
var unshown = map[string]int{}
`

// notName matches each character that a package name never holds.
var notName = regexp.MustCompile(`[^a-z0-9]`)

// packageName is the name of the package at the root. Where the root holds none, it is made from the module's path.
func (p project) packageName() (string, error) {
	if name, err := p.goRun("list", "-f", "{{.Name}}", "."); err == nil {
		return strings.TrimSpace(string(name)), nil
	}

	name, err := p.name()
	name = notName.ReplaceAllString(strings.ToLower(name), "")
	if name == "" || name[0] <= '9' {
		name = "root" + name
	}

	return name, err
}

// majorVersion matches the last element of a module path that names a major version, such as v2.
var majorVersion = regexp.MustCompile(`/v[0-9]+$`)

// name is the last element of the module's path, before any major version.
func (p project) name() (string, error) {
	mod, err := p.goRun("list", "-m")
	return path.Base(majorVersion.ReplaceAllString(strings.TrimSpace(string(mod)), "")), err
}

// readme writes a README.md that holds its title alone, where the root has none.
func (p project) readme() error {
	name, err := p.name()
	if err != nil {
		return err
	}

	return p.start("README.md", []byte("# "+name+"\n"))
}

// rulesFile holds the project's own rules, which add to the guide.
const rulesFile = "docs/practices.md"

// rulesSource is rulesFile, for a module of the name that fills its verb.
const rulesSource = `# Practices

How Go code is written and judged in %[1]s. [guide.md](guide.md) holds the rules that %[1]s shares with other projects,
and this file holds its own. A section with the name of one in the guide adds to that section. Where the two differ,
this file decides. The rules for prose are in [prose.md](../.claude/agents/prose.md), under "This project".

## Traps

A trap is a mistake that the compiler, the tests and the linters all pass. Each trap here names the doc that holds its
fact. There is none yet.
`

// rules writes a rulesFile with no rule in it, where the project has none.
func (p project) rules() error {
	name, err := p.name()
	if err != nil {
		return err
	}

	return p.start(rulesFile, fmt.Appendf(nil, rulesSource, name))
}

// required is the version of this module that go.mod requires, or "" where it requires none. Where go.mod replaces this
// module, its version names nothing, so required is p.version if that is set.
func (p project) required() (string, error) {
	out, err := p.goRun("mod", "edit", "-json")
	if err != nil {
		return "", err
	}

	type mod struct{ Path, Version string }
	var file struct {
		Require []mod
		Replace []struct{ Old mod }
	}
	if err := json.Unmarshal(out, &file); err != nil {
		return "", err
	}

	version := ""
	for _, r := range file.Require {
		if r.Path == module {
			version = r.Version
		}
	}

	for _, r := range file.Replace {
		if r.Old.Path == module {
			version = cmp.Or(p.version, version)
		}
	}

	return version, nil
}

// otherVersion refuses a go.mod that requires another version of this module than p.version. The root tests that adopt
// writes could call a check which that version lacks.
func (p project) otherVersion() error {
	required, err := p.required()
	if err != nil {
		return err
	}

	if p.version == "" || slices.Contains([]string{"", p.version}, required) {
		return nil
	}

	return fmt.Errorf("go.mod requires %[1]s %[2]s, and this adopt is of %[3]s: run go run -mod=mod %[1]s/cmd/adopt, "+
		"which is of %[2]s. To upgrade, run go get %[1]s@latest before it", module, required, p.version)
}

// requirements brings go.mod and go.sum to hold this module, and a tool line for each of toolPaths. Where a go command
// fails, it puts both files back.
func (p project) requirements() error {
	files := []string{filepath.Join(p.root, "go.mod"), filepath.Join(p.root, "go.sum")}
	var was [][]byte
	for _, file := range files {
		body, err := os.ReadFile(file)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}

		was = append(was, body)
	}

	err := p.addTools()
	if err == nil {
		return nil
	}

	for i, file := range files {
		if was[i] == nil {
			_ = os.Remove(file)
			continue
		}

		err = errors.Join(err, os.WriteFile(file, was[i], 0o644))
	}

	return err
}

// addTools runs the go commands of requirements.
func (p project) addTools() error {
	required, err := p.required()
	if err != nil {
		return err
	}

	if required == "" {
		if _, err := p.goRun("get", module+"@"+cmp.Or(p.version, "latest")); err != nil {
			return err
		}
	}

	edit := []string{"mod", "edit"}
	for _, tool := range toolPaths {
		edit = append(edit, "-tool="+tool)
	}

	if _, err := p.goRun(edit...); err != nil {
		return err
	}

	_, err = p.goRun("mod", "tidy")
	return err
}

// tidy runs go mod tidy, then go mod vendor in a module that vendors.
func (p project) tidy() error {
	if _, err := p.goRun("mod", "tidy"); err != nil {
		return err
	}

	if _, err := os.Stat(filepath.Join(p.root, "vendor", "modules.txt")); err != nil {
		return nil
	}

	_, err := p.goRun("mod", "vendor")
	return err
}

// version is the version of this module that the running command was built from, or "" for a build that names none.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "(devel)" {
		return ""
	}

	return info.Main.Version
}

// guideFile is the project's copy of the guide.
const guideFile = "docs/guide.md"

// ownGuide refuses a guideFile that does not start with the guide's title, since the project wrote it.
func (p project) ownGuide() error {
	got, err := os.ReadFile(filepath.Join(p.root, guideFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	title, _, _ := strings.Cut(practices.Guide, "\n")
	if err == nil && !strings.HasPrefix(string(got), title+"\n") {
		err = fmt.Errorf("%s is the project's own, and adopt writes the guide there: move it first", guideFile)
	}

	return err
}

// guide brings guideFile to the guide.
func (p project) guide() error { return p.bring(guideFile, []byte(practices.Guide)) }

// proseFile is the project's copy of the prose agent, with the project's own rules below practices.ProseMark.
const proseFile = ".claude/agents/prose.md"

// proseRules is what adopt writes below practices.ProseMark in a new proseFile, for the project to add its rules to.
const proseRules = "\n## This project\n"

// ownProse refuses a proseFile that lacks practices.ProseMark, since adopt cannot tell the project's rules from the
// agent's.
func (p project) ownProse() error {
	held, err := os.ReadFile(filepath.Join(p.root, proseFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err == nil && !bytes.Contains(held, []byte(practices.ProseMark)) {
		err = fmt.Errorf("%s is the project's own: move it, run adopt, then add its rules at the end of the new file",
			proseFile)
	}

	return err
}

// prose brings proseFile to the agent's text, and keeps what is below practices.ProseMark.
func (p project) prose() error {
	held, err := os.ReadFile(filepath.Join(p.root, proseFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	rules := []byte(proseRules)
	if _, below, found := bytes.Cut(held, []byte(practices.ProseMark)); found {
		rules = bytes.TrimPrefix(below, []byte("\n"))
	}

	return p.bring(proseFile, slices.Concat([]byte(practices.ProseAgent), rules))
}

// instructionsFile is what Claude Code loads into each session in the project.
const instructionsFile = "CLAUDE.md"

// instructionsSource is instructionsFile, for a module of the name that fills its verb. It names the guide in words,
// since repotest.Context fails on a line that imports a file.
const instructionsSource = `# %s

Read [docs/guide.md](docs/guide.md) before you write, change or review Go code here. It says how the code is written and
judged. It is a copy of the practices module's guide, so never edit it. Then read
[docs/practices.md](docs/practices.md), which holds this project's own rules and decides where the two differ.
`

// instructions is the step that tells agents of guideFile: it writes instructionsFile, or asks the owner of one to name
// guideFile there. It is nil where instructionsFile names guideFile.
func (p project) instructions() (func() error, error) {
	held, err := os.ReadFile(filepath.Join(p.root, instructionsFile))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return p.writeInstructions, nil
	case err != nil || bytes.Contains(held, []byte(guideFile)):
		return nil, err
	}

	return func() error {
		_, err := fmt.Fprintf(p.out, "tell agents in %s to read %s before they write Go code\n", instructionsFile,
			guideFile)
		return err
	}, nil
}

// writeInstructions writes instructionsFile.
func (p project) writeInstructions() error {
	name, err := p.name()
	if err != nil {
		return err
	}

	return p.write(instructionsFile, fmt.Appendf(nil, instructionsSource, name))
}

// settingsFile holds the project's hooks for Claude Code.
const settingsFile = ".claude/settings.json"

// settings is settingsFile with an agentcheck entry added for each hook event that runs none. It is nil where each
// event runs one.
func (p project) settings() ([]byte, error) {
	settings := map[string]json.RawMessage{}
	events := map[string][]json.RawMessage{}
	if err := p.readSettings(settings, events); err != nil {
		return nil, fmt.Errorf("%s: %w", settingsFile, err)
	}

	added := false
	entries := agenthook.Entries(nil)
	for _, event := range slices.Sorted(maps.Keys(entries)) {
		if slices.ContainsFunc(events[event], runsAgentcheck) {
			continue
		}

		entry, err := marshal(entries[event])
		if err != nil {
			return nil, err
		}

		events[event] = append(events[event], entry)
		added = true
	}

	if !added {
		return nil, nil
	}

	hooks, err := marshal(events)
	if err != nil {
		return nil, err
	}

	settings["hooks"] = hooks
	return marshal(settings)
}

// readSettings adds to settings each setting that settingsFile holds, and to events the entries of each hook event. A
// missing file, or a null, adds nothing.
func (p project) readSettings(settings map[string]json.RawMessage, events map[string][]json.RawMessage) error {
	raw, err := os.ReadFile(filepath.Join(p.root, settingsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err == nil {
		err = fill(raw, settings)
	}

	if hooks := settings["hooks"]; err == nil && hooks != nil {
		err = fill(hooks, events)
	}

	return err
}

// fill adds to into the keys of the JSON object raw. A null adds none.
func fill[V any](raw []byte, into map[string]V) error {
	var held map[string]V
	err := json.Unmarshal(raw, &held)
	maps.Copy(into, held)
	return err
}

// runsAgentcheck reports whether entry, one of a hook event, runs go tool agentcheck, with any checks.
func runsAgentcheck(entry json.RawMessage) bool { return bytes.Contains(entry, []byte(agenthook.Run)) }

// marshal is v as indented JSON. Unlike json.Marshal, it keeps the && of a command as it is.
func marshal(v any) ([]byte, error) {
	var text bytes.Buffer
	enc := json.NewEncoder(&text)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	err := enc.Encode(v)
	return text.Bytes(), err
}

// start writes body to name, where the project has no such file.
func (p project) start(name string, body []byte) error {
	if _, err := os.Stat(filepath.Join(p.root, name)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return p.write(name, body)
}

// bring writes body to name, where the file there differs.
func (p project) bring(name string, body []byte) error {
	held, err := os.ReadFile(filepath.Join(p.root, name))
	if err == nil && bytes.Equal(held, body) {
		return nil
	}

	return p.write(name, body)
}

// write writes body to name, a path from the root, makes the directories above it, and names it on p.out.
func (p project) write(name string, body []byte) error {
	file := filepath.Join(p.root, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}

	if err := os.WriteFile(file, body, 0o644); err != nil {
		return err
	}

	fmt.Fprintln(p.out, "wrote", name)
	return nil
}

// goRun runs the go command with args at the root, and returns what it printed to its standard output. It
// reads no go.work, whose other modules would answer for this one. It reads no vendor directory either, which is behind
// go.mod until tidy ends.
func (p project) goRun(args ...string) ([]byte, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = p.root
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS="+os.Getenv("GOFLAGS")+" -mod=mod")
	var failed bytes.Buffer
	cmd.Stderr = &failed
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %w\n%s", strings.Join(args, " "), err, failed.Bytes())
	}

	return out, nil
}
