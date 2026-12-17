// Command adopt sets a Go module up to be held to the guide. Run it at the module's root:
//
//	$ go run github.com/fwilkerson/practices/cmd/adopt@latest
//	wrote style_test.go
//	wrote README.md
//	wrote docs/guide.md
//	wrote .claude/agents/prose.md
//	wrote CLAUDE.md
//	wrote .claude/settings.json
//	run go test . at the root, and fix what it finds
//
// It leaves the module with:
//
//   - go.mod: this module, and a tool line for each command that repotest or a hook runs
//   - style_test.go: a root test that calls each check of repotest
//   - docs/guide.md: the guide, as go tool guide prints it
//   - CLAUDE.md: a line that tells agents to read the guide, where the module had no such file
//   - .claude/agents/prose.md: an agent that judges prose by the guide, then the project's own rules for it
//   - .claude/settings.json: the hook entries that run go tool agentcheck
//   - README.md: a title alone, since the root test reads the file
//
// In prose.md, a comment line ends the agent's text, and the project's rules go below it, under "This project". adopt
// writes over what is above that line, and keeps what is below.
//
// Run it again at any time. It writes a file only where that file is missing or behind, and names each one it wrote. It
// never changes a README.md, a CLAUDE.md, or a root test that calls repotest. Where a CLAUDE.md of the project's own
// does not name docs/guide.md, adopt asks for a line that does. A hook event that runs agentcheck stays as it is. The
// other settings stay too, with their keys sorted. Where go.mod already requires this module, its version stays. go
// get raises a go line older than this module's, and go mod tidy tidies the rest. In a module that vendors, adopt runs
// go mod vendor too.
//
// It refuses a directory with no go.mod, and settings or a CLAUDE.md it cannot read. It refuses a style_test.go that
// calls no repotest, and a docs/guide.md that is no copy of the guide. It also refuses a prose.md that lacks the last
// line of the agent's text. A refusal leaves each file as it was. So does a module that go get cannot fetch, or that go
// mod tidy cannot load.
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

	if err := (project{root: ".", out: os.Stdout}).adopt(); err != nil {
		log.Fatal(err)
	}
}

// project is the Go module at root. Each file that adopt writes there is named on out.
type project struct {
	root string
	out  io.Writer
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

	if err := cmp.Or(p.ownGuide(), p.ownProse()); err != nil {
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
	steps := []func() error{p.requirements, p.rootTest, p.readme, p.tidy, p.guide, p.prose}
	if tested {
		steps = slices.Delete(steps, 1, 2)
	}

	if instructions != nil {
		steps = append(steps, instructions)
	}

	if settings != nil {
		steps = append(steps, func() error { return p.write(settingsFile, settings) })
	}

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

// rootTest writes testFile, which calls each check of repotest.
func (p project) rootTest() error {
	pkg, err := p.packageName()
	if err != nil {
		return err
	}

	return p.write(testFile, fmt.Appendf(nil, testSource, pkg))
}

// testSource is testFile, for a root package of the name that fills its verb.
const testSource = `package %s_test

import (
	"testing"

	"github.com/fwilkerson/practices/repotest"
)

func TestStyle(t *testing.T)  { repotest.Style(t) }
func TestModern(t *testing.T) { repotest.Modern(t) }
func TestGuide(t *testing.T)  { repotest.Guide(t, "docs/guide.md") }
func TestProse(t *testing.T)  { repotest.ProseAgent(t) }
func TestNames(t *testing.T)  { repotest.Names(t, "README.md") }
func TestLinks(t *testing.T)  { repotest.Links(t, "README.md") }
func TestHealth(t *testing.T) { repotest.Health(t, held) }
func TestAgent(t *testing.T)  { repotest.AgentCheck(t) }
func TestDead(t *testing.T)   { repotest.Dead(t) }
func TestParams(t *testing.T) { repotest.Params(t) }

// held is the score of each file under 10. Each stays until its failures are fixed.
var held = map[string]string{}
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
	if _, err := os.Stat(filepath.Join(p.root, "README.md")); !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	name, err := p.name()
	if err != nil {
		return err
	}

	return p.write("README.md", []byte("# "+name+"\n"))
}

// requires reports whether go.mod requires this module.
func (p project) requires() bool {
	_, err := p.goRun("list", "-m", module)
	return err == nil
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
	if !p.requires() {
		if _, err := p.goRun("get", module+"@"+version()); err != nil {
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

	_, err := p.goRun("mod", "tidy")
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

// release matches the version of a tagged release, and no pseudo-version.
var release = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// version is the release of this module that the running command was built from, or latest for any other build.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || !release.MatchString(info.Main.Version) {
		return "latest"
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

// guide brings guideFile to the guide of the version that go.mod names.
func (p project) guide() error {
	want, err := p.goRun("tool", "guide")
	if err != nil {
		return err
	}

	got, err := os.ReadFile(filepath.Join(p.root, guideFile))
	if err == nil && bytes.Equal(got, want) {
		return nil
	}

	return p.write(guideFile, want)
}

// proseFile is the project's copy of the prose agent, with the project's own rules below proseMark.
const proseFile = ".claude/agents/prose.md"

// proseMark is the last line of the prose agent's text.
var proseMark = strings.TrimSpace(practices.ProseAgent[strings.LastIndex(practices.ProseAgent, "<!--"):])

// proseRules is what adopt writes below proseMark in a new proseFile, for the project to add its rules to.
const proseRules = "\n## This project\n"

// ownProse refuses a proseFile that lacks proseMark, since adopt cannot tell the project's rules from the agent's.
func (p project) ownProse() error {
	held, err := os.ReadFile(filepath.Join(p.root, proseFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err == nil && !bytes.Contains(held, []byte(proseMark)) {
		err = fmt.Errorf("%s is the project's own: move it, run adopt, then add its rules at the end of the new file",
			proseFile)
	}

	return err
}

// prose brings proseFile to the agent of the version that go.mod names, and keeps what is below proseMark. It writes
// nothing where that version holds no agent.
func (p project) prose() error {
	dir, err := p.goRun("list", "-m", "-f", "{{.Dir}}", module)
	if err != nil {
		return err
	}

	agent, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(dir)), "prose.md"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	held, err := os.ReadFile(filepath.Join(p.root, proseFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	rules := []byte(proseRules)
	if _, below, found := bytes.Cut(held, []byte(proseMark)); found {
		rules = bytes.TrimPrefix(below, []byte("\n"))
	}

	want := slices.Concat(agent, rules)
	if bytes.Equal(held, want) {
		return nil
	}

	return p.write(proseFile, want)
}

// instructionsFile is what Claude Code loads into each session in the project.
const instructionsFile = "CLAUDE.md"

// instructionsSource is instructionsFile, for a module of the name that fills its verb. It names the guide in words,
// since repotest.Context fails on a line that imports a file.
const instructionsSource = `# %s

Read [docs/guide.md](docs/guide.md) before you write, change or review Go code here. It says how the code is written and
judged. It is a copy of the practices module's guide, so never edit it.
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
