// Package gocmd starts the go command from a test, and passes on the flag -trimpath if go test ran with -trimpath:
//
//	go test ./...            gocmd.Command("", "fix", "-diff", "./...") runs go fix with no flag added
//	go test -trimpath ./...  the same call runs go fix with -trimpath in GOFLAGS
//
// go test -trimpath compiles each package without the package's directory. A go command that then runs without
// -trimpath compiles the package again, with the directory in the result. So Go's build cache holds both copies, and
// another for each checkout.
//
// go tool ignores -trimpath when go tool builds a tool. A tool of the project's own module still gets a second copy.
package gocmd

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Command returns the go command with args, to run in dir, or in the working directory if dir is empty. If go test
// built the running test with -trimpath, Command adds -trimpath to the GOFLAGS that the go command would use.
func Command(dir string, args ...string) *exec.Cmd {
	_, source, _, _ := runtime.Caller(0)
	return command(source, dir, args...)
}

// command adds -trimpath if source, the name that this binary gives a source file, is not a full path. -trimpath turns
// the first of these names into the second:
//
//	/Users/ada/practices/internal/gocmd/gocmd.go
//	github.com/fwilkerson/practices/internal/gocmd/gocmd.go
func command(source, dir string, args ...string) *exec.Cmd {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	if !filepath.IsAbs(source) {
		// GOFLAGS in the environment hides the flags that go env -w stored, so ask go for both.
		flags := exec.Command("go", "env", "GOFLAGS")
		flags.Dir = dir
		// If go env fails, cmd fails too, and the caller of Command reports the failure.
		out, _ := flags.Output()
		own := strings.TrimSpace(string(out))
		cmd.Env = append(cmd.Environ(), "GOFLAGS="+strings.TrimSpace(own+" -trimpath"))
	}

	return cmd
}
