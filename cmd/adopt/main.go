// Command adopt sets a Go module up to be held to the guide. Run it at the module's root:
//
//	$ go run github.com/fwilkerson/practices/cmd/adopt@latest
//	wrote style_test.go
//	wrote README.md
//	wrote docs/guide.md
//	wrote .claude/settings.json
//	run go test . at the root, and fix what it finds
//
// It leaves the module with:
//
//   - go.mod: this module, and a tool line for each command that repotest or a hook runs
//   - style_test.go: a root test that calls each check of repotest
//   - docs/guide.md: the guide, as go tool guide prints it
//   - .claude/settings.json: the hook entries that run go tool agentcheck
//   - README.md: a title alone, since the root test reads the file
//
// Run it again at any time. It writes a file only where that file is missing or behind, and names each one it wrote. It
// never changes a README.md, or a root test that calls repotest. A hook event that runs agentcheck gets no second
// entry. The other settings stay, with their keys sorted. Where go.mod already requires this module, its version
// stays. It refuses a directory with no go.mod, and a style_test.go that calls no repotest. A refusal, or a module
// that go get cannot fetch, leaves every file as it was.
//
// It leaves out the tool line of inspect, which needs a licensed GoLand.
package main

import (
	"bytes"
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

// adopt does what the package doc says. It writes the root test before go mod tidy, which reads its imports.
func (p project) adopt() error {
	if _, err := os.Stat(filepath.Join(p.root, "go.mod")); err != nil {
		return fmt.Errorf("run it at the root of a Go module: %w", err)
	}

	tested, err := p.tested()
	if err != nil {
		return err
	}

	steps := []func() error{p.require, p.rootTest, p.readme, p.tools, p.guide, p.hooks}
	if tested {
		steps = slices.Delete(steps, 1, 2)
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

// require adds this module to go.mod, where go.mod lacks it.
func (p project) require() error {
	if _, err := p.goRun("list", "-m", module); err == nil {
		return nil
	}

	_, err := p.goRun("get", module+"@"+version())
	return err
}

// tools gives go.mod a tool line for each of toolPaths, and brings go.sum up to date.
func (p project) tools() error {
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

// guide brings docs/guide.md to the guide of the version that go.mod names.
func (p project) guide() error {
	want, err := p.goRun("tool", "guide")
	if err != nil {
		return err
	}

	got, err := os.ReadFile(filepath.Join(p.root, "docs", "guide.md"))
	switch {
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return err
	case err == nil && bytes.Equal(got, want):
		return nil
	}

	return p.write("docs/guide.md", want)
}

// hooks adds an agentcheck entry to .claude/settings.json for each hook event that runs none.
func (p project) hooks() error {
	const name = ".claude/settings.json"
	settings := map[string]json.RawMessage{}
	events := map[string][]json.RawMessage{}
	raw, err := os.ReadFile(filepath.Join(p.root, name))
	if err == nil {
		err = json.Unmarshal(raw, &settings)
	}

	if held := settings["hooks"]; err == nil && held != nil {
		err = json.Unmarshal(held, &events)
	}

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s: %w", name, err)
	}

	added := false
	entries := agenthook.Entries(nil)
	for _, event := range slices.Sorted(maps.Keys(entries)) {
		if slices.ContainsFunc(events[event], runsAgentcheck) {
			continue
		}

		entry, err := marshal(entries[event])
		if err != nil {
			return err
		}

		events[event] = append(events[event], entry)
		added = true
	}

	if !added {
		return nil
	}

	if settings["hooks"], err = marshal(events); err != nil {
		return err
	}

	text, err := marshal(settings)
	if err != nil {
		return err
	}

	return p.write(name, text)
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

// goRun runs the go command with args at the root, and returns what it printed to its standard output.
func (p project) goRun(args ...string) ([]byte, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = p.root
	var failed bytes.Buffer
	cmd.Stderr = &failed
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %w\n%s", strings.Join(args, " "), err, failed.Bytes())
	}

	return out, nil
}
