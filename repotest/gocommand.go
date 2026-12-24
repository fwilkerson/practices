package repotest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/claim"
	"github.com/fwilkerson/practices/internal/style"
)

// Commands fails t for each call such as exec.Command("go", "list") in the root package's tests, and reads no other
// package. Those tests call [Go] instead, whose doc says why.
func Commands(t testing.TB) {
	t.Helper()
	for _, path := range style.Files(".", "*_test.go") {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		claim.Must(t, err)

		// A plain loop, since a failure in the body of a range over a func names a line of package ast.
		for _, n := range slices.Collect(ast.Preorder(f)) {
			if call, ok := n.(*ast.CallExpr); ok && startsGo(call) {
				t.Errorf("%s:%d: go test cannot see what this go command reads, and may repeat an old pass. "+
					"Start it with repotest.Go, which also passes on -trimpath.",
					path, fset.PositionFor(call.Pos(), false).Line)
			}
		}
	}
}

// Go runs the go command with args, and returns what it prints to stdout. A test that lists its module's packages:
//
//	out, err := repotest.Go(t, "list", "./...")
//	claim.Must(t, err)
//
// The error holds what the go command printed to stderr. Where the go command succeeds, Go logs that to t instead, such
// as a warning that a pattern matches no package. Go returns stdout in both cases, so a test can want a failure:
//
//	out, err := repotest.Go(t, "test", "-C", dir, ".")
//	if err == nil || !strings.Contains(out, "FAIL: TestTotal") {
//		t.Errorf("go test = %v, want TestTotal to fail:\n%s", err, out)
//	}
//
// The go command runs in the working directory, or in dir where -C dir follows the verb. It sees each variable that
// t.Setenv sets, such as GOOS.
//
// Through os/exec, the go command has two faults that Go mends:
//
//   - go test cannot see which files the go command reads, so it may repeat an old pass from its cache. Go has go test
//     watch each file that args names, and each below the working directory except in a hidden directory.
//   - Where go test runs with -trimpath, a go command without the flag compiles each package again. Go passes it on.
func Go(t testing.TB, args ...string) (stdout string, err error) {
	t.Helper()
	stdout, stderr, err := runGo(args...)
	command := "go " + strings.Join(args, " ")
	switch {
	case err != nil:
		return stdout, fmt.Errorf("%s: %w\n%s", command, err, stderr)
	case stderr != "":
		t.Logf("%s:\n%s", command, stderr)
	}

	return stdout, nil
}

// startsGo reports whether call is one such as exec.Command("go", "list") or exec.CommandContext(ctx, "go", "list").
func startsGo(call *ast.CallExpr) bool {
	program := slices.Index([]string{"exec.Command", "exec.CommandContext"}, types.ExprString(call.Fun))
	return program >= 0 && len(call.Args) > program && types.ExprString(call.Args[program]) == `"go"`
}
