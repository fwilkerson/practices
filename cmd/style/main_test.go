package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/capture"
	"github.com/fwilkerson/practices/claim"
)

// broken is a file that breaks each rule but the order of declarations, which TestOrder covers. It is not formatted,
// and it has a wide line and a long sentence. It lacks a blank line after a brace, and holds one between an assignment
// and the if that checks it.
var broken = `package order

import "fmt"

// Total is the ` + strings.Repeat("whole ", 24) + `sum.
func Total(items []int) int {
	sum:=0
	for _, item := range items {
		sum += item
	}
	n := len(items)

	if n > 0 {
		fmt.Println("` + strings.Repeat("wide ", 22) + `")
	}
	if n > 9 {
		return 0
	}
	return sum
}
`

// TestCommand runs go tool style as its user does, on a module that holds broken.
func TestCommand(t *testing.T) {
	bin, dir := build(t), t.TempDir()
	claim.Must(t, os.MkdirAll(filepath.Join(dir, "order"), 0o755))
	claim.Must(t, os.WriteFile(filepath.Join(dir, "order", "order.go"), []byte(broken), 0o644))
	long := "Each order holds " + strings.Repeat("an item and ", 8) + "a total.\n"
	claim.Must(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Shop\n\n"+long), 0o644))
	captures := filepath.Join(dir, "order", "testdata", "shown")
	claim.Must(t, os.MkdirAll(captures, 0o755))
	claim.Must(t, os.WriteFile(filepath.Join(captures, "TestTotal.txtar"),
		[]byte("TestTotal shows each state below.\n-- an order --\n"+long), 0o644))
	for _, tc := range []struct {
		state string
		args  []string
	}{
		{"a file that breaks each rule but the order", []string{"-l", "."}},
		{"a doc with a long sentence", []string{"-l", "README.md"}},
		{"a fix of the rules that style fixes", []string{"."}},
		{"a directory that does not exist", []string{"ordr"}},
		{"a list of the flags", []string{"-h"}},
	} {
		shown, _ := run(bin, dir, tc.args...)
		capture.Text(t, tc.state, shown)
	}
}

// build returns the path of the command, built.
func build(t *testing.T) string {
	bin := filepath.Join(t.TempDir(), "style")
	out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	return bin
}

// run runs the command at bin in dir, and returns its command line and output as its user sees them.
func run(bin, dir string, args ...string) (string, error) {
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return "$ go tool style " + strings.Join(args, " ") + "\n" + strings.ReplaceAll(string(out), bin, "style"), err
}
