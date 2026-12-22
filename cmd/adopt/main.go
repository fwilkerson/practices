// Command adopt sets a Go module up to follow the guide that go tool guide prints. It adds tests that fail where the
// code breaks a rule that a tool can count, and tells agents to read the guide. Run it at the module's root:
//
//	$ go run github.com/fwilkerson/practices/cmd/adopt@latest
//	wrote style_test.go
//	wrote arch_test.go
//	wrote README.md
//	wrote docs/practices.md
//	wrote docs/guide.md
//	wrote CLAUDE.md
//	run go test . at the root, and fix what it finds
//
// It leaves the module with:
//
//   - go.mod: the practices module, and a tool line for each command that repotest or a developer runs
//   - style_test.go: a root test that calls most checks of repotest
//   - arch_test.go: a root test that calls repotest.Outside, and a place for your own rules
//   - docs/guide.md: the guide, as go tool guide prints it
//   - docs/practices.md: a place for your own rules, which add to the guide
//   - CLAUDE.md: a line that tells agents to read the guide
//   - README.md: a title alone
//
// # Run it again
//
// After an upgrade of this module, run the adopt of the version that go.mod names:
//
//	$ go run -mod=mod github.com/fwilkerson/practices/cmd/adopt
//
// It writes a file only where that file is missing or behind, and prints each file it wrote, except go.mod, go.sum and
// those under vendor.
//
// # What the project wrote
//
// adopt never changes a README.md, a CLAUDE.md, a docs/practices.md or an arch_test.go that the module already has.
// Where that CLAUDE.md does not name docs/guide.md, adopt asks for a line that does. It does write over your edits to
// docs/guide.md.
//
// Where a root test imports repotest, adopt writes no root test. It prints each check that your root tests lack. Where
// it does write root tests, and yours in the same _test package already declare a name such as TestLinks, its func is
// TestLinks2.
//
// adopt neither calls nor prints repotest.Context and repotest.Facts, which need limits and facts of your own.
//
// In go.mod, adopt drops the tool line of a command that this module no longer has. It raises a go line older than this
// module's, and runs go mod tidy, then go mod vendor where you vendor.
//
// # When it refuses
//
// adopt refuses to run, and leaves each file as it was, where it finds:
//
//   - a directory with no go.mod
//   - a go.mod that requires another version of this module than adopt's own
//   - a CLAUDE.md that it cannot read
//   - a root test that it cannot parse
//   - a style_test.go, where no root test imports repotest
//   - a docs/guide.md whose title is not the guide's
//   - a .claude/settings.json with hooks for go tool agentcheck, which practices v0.13.0 removed
//
// It also leaves each file as it was where its go get or go mod tidy fails.
package main

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
)

// module is the import path of this module.
const module = "github.com/fwilkerson/practices"

// project is the Go module that adopt sets up.
type project struct {
	root    string
	out     io.Writer
	version string // adopt's own version, such as v0.9.0, or "" for a build that names none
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

// adopt makes every check that can refuse the project before the first step, since a refusal must leave each file as it
// was.
func (p project) adopt() error {
	if _, err := os.Stat(filepath.Join(p.root, "go.mod")); err != nil {
		return fmt.Errorf("run it at the root of a Go module: %w", err)
	}

	hasRootTests, err := p.importsRepotest()
	if err != nil {
		return err
	}

	if err := cmp.Or(p.refuseOtherVersion(), p.refuseOwnGuide(), p.refuseGoneHook()); err != nil {
		return err
	}

	if _, err := p.read(instructionsFile); err != nil {
		return err
	}

	steps := []func() error{p.addTools}
	if !hasRootTests {
		steps = append(steps, p.writeRootTests)
	}

	// addTools ran go mod tidy too, but before the root tests imported repotest.
	steps = append(steps, p.startDocs, p.tidy, p.updateGuide, p.instructAgents, p.printUncalled)
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	fmt.Fprintln(p.out, "run go test . at the root, and fix what it finds")
	return nil
}

// read returns the file at name, a path from the root, or nil where there is none.
func (p project) read(name string) ([]byte, error) {
	body, err := os.ReadFile(filepath.Join(p.root, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	return body, err
}

// write writes body to name, a path from the root, and tells the user.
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

func (p project) writeIfAbsent(name string, body []byte) error {
	if _, err := os.Stat(filepath.Join(p.root, name)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return p.write(name, body)
}

func (p project) writeIfChanged(name string, body []byte) error {
	held, err := p.read(name)
	if err != nil || bytes.Equal(held, body) {
		return err
	}

	return p.write(name, body)
}

// version is the version of this module that the running command was built from, or "" for a build that names none.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "(devel)" {
		return ""
	}

	return info.Main.Version
}
