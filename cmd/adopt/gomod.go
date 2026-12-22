package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// toolPaths are the commands that get a tool line in go.mod.
var toolPaths = []string{
	module + "/cmd/guide",
	module + "/cmd/health",
	module + "/cmd/size",
	module + "/cmd/style",
	"golang.org/x/tools/cmd/deadcode", // repotest.Dead runs it
	"mvdan.cc/unparam",                // repotest.Params runs it
}

// goneToolPaths are commands that older versions had a project add. go mod tidy fails on a tool line for a command that
// this module no longer has.
var goneToolPaths = []string{
	module + "/cmd/agentcheck",
	module + "/cmd/inspect",
	module + "/cmd/prose",
}

// addTools adds this module and toolPaths to go.mod, and drops goneToolPaths. Where a go command fails, it puts go.mod
// and go.sum back.
func (p project) addTools() error {
	files := []string{"go.mod", "go.sum"}
	before := map[string][]byte{}
	for _, name := range files {
		body, err := p.read(name)
		if err != nil {
			return err
		}

		before[name] = body
	}

	err := p.editGoMod()
	if err == nil {
		return nil
	}

	for _, name := range files {
		file := filepath.Join(p.root, name)
		if before[name] == nil {
			_ = os.Remove(file)
			continue
		}

		err = errors.Join(err, os.WriteFile(file, before[name], 0o644))
	}

	return err
}

func (p project) editGoMod() error {
	required, err := p.requiredVersion()
	if err != nil {
		return err
	}

	if required == "" {
		if _, err := p.runGo("get", module+"@"+cmp.Or(p.version, "latest")); err != nil {
			return err
		}
	}

	edit := []string{"mod", "edit"}
	for _, tool := range toolPaths {
		edit = append(edit, "-tool="+tool)
	}

	for _, tool := range goneToolPaths {
		edit = append(edit, "-droptool="+tool)
	}

	if _, err := p.runGo(edit...); err != nil {
		return err
	}

	_, err = p.runGo("mod", "tidy")
	return err
}

// name is the module's name, such as shop for example.com/shop/v2.
func (p project) name() (string, error) {
	mod, err := p.runGo("list", "-m")
	unversioned := regexp.MustCompile(`/v[0-9]+$`).ReplaceAllString(strings.TrimSpace(string(mod)), "")
	return path.Base(unversioned), err
}

// refuseOtherVersion refuses a go.mod that requires another version of this module than adopt's own. The root tests
// that adopt writes could call a check which that version lacks.
func (p project) refuseOtherVersion() error {
	required, err := p.requiredVersion()
	if err != nil {
		return err
	}

	if p.version == "" {
		return nil
	}

	if required == "" || required == p.version {
		return nil
	}

	return fmt.Errorf("go.mod requires %[1]s %[2]s, and this adopt is of %[3]s: run go run -mod=mod %[1]s/cmd/adopt, "+
		"which is of %[2]s. To upgrade, run go get %[1]s@latest before it", module, required, p.version)
}

// requiredVersion is the version of this module that go.mod requires, or "" where it requires none.
func (p project) requiredVersion() (string, error) {
	out, err := p.runGo("mod", "edit", "-json")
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

	// Go ignores the version of a module that go.mod replaces, such as v0.0.0, so adopt must not refuse that version. A
	// replace line that names a version replaces only that one.
	for _, r := range file.Replace {
		if r.Old == (mod{Path: module}) || r.Old == (mod{module, version}) {
			version = cmp.Or(p.version, version)
		}
	}

	return version, nil
}

// runGo runs the go command with args at the root, and returns what it printed to its standard output. It reads no
// go.work, whose other modules would answer for this one. It reads no vendor directory either, which is behind go.mod
// until tidy ends.
func (p project) runGo(args ...string) ([]byte, error) {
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

// tidy runs go mod tidy, then go mod vendor in a module that vendors.
func (p project) tidy() error {
	if _, err := p.runGo("mod", "tidy"); err != nil {
		return err
	}

	if _, err := os.Stat(filepath.Join(p.root, "vendor", "modules.txt")); err != nil {
		return nil
	}

	_, err := p.runGo("mod", "vendor")
	return err
}
