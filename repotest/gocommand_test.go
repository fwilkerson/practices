package repotest

import (
	"strings"
	"testing"

	"github.com/fwilkerson/practices/capture"
	"github.com/fwilkerson/practices/claim"
)

func TestCommands(t *testing.T) {
	root := t.TempDir()
	write(t, root, "arch_test.go", `package shop_test

import (
	"os/exec"
	"testing"
)

func TestArch(t *testing.T) {
	_ = exec.Command("go", "list", "./...")
	_ = exec.CommandContext(t.Context(), "go", "list", "./...")
	_ = exec.Command("git", "log", "go")
	_ = exec.CommandContext(t.Context(), "git", "go")
}
`)
	write(t, root, "shop.go", "package shop\n\nimport \"os/exec\"\n\nvar List = exec.Command(\"go\", \"list\")\n")
	t.Chdir(root)

	const fix = ": go test cannot see what this go command reads, and may repeat an old pass. " +
		"Start it with repotest.Go, which also passes on -trimpath."
	want := []string{"arch_test.go:9" + fix, "arch_test.go:10" + fix}
	got := failures(func(t testing.TB) { Commands(t) })
	if diff := claim.Diff(want, got); diff != "" {
		t.Errorf("Commands' problems differ (-want +got):\n%s", diff)
	}

	capture.Text(t, "two go commands started through os/exec", strings.Join(got, "\n"))
}

// TestGo runs a fake go command, which prints a line to stdout and one to stderr. It succeeds unless its argument is
// fail.
func TestGo(t *testing.T) {
	fakeGo(t, "echo out; echo warning >&2; test \"$1\" != fail")
	for arg, want := range map[string]struct {
		err    string
		logged []string
	}{
		"list": {logged: []string{"go list:\nwarning\n"}},
		"fail": {err: "go fail: exit status 1\nwarning\n"},
	} {
		t.Run(arg, func(t *testing.T) {
			var r recorder
			out, err := Go(&r, arg)
			message := ""
			if err != nil {
				message = err.Error()
			}

			if !claim.Holds(out == "out\n", message == want.err, len(r.lines) == 0) {
				t.Errorf("Go = %q, %q, and failed the test with %q; want the stdout, the error %q, and no failure",
					out, message, r.lines, want.err)
			}

			if diff := claim.Diff(want.logged, r.logs); diff != "" {
				t.Errorf("Go's log differs (-want +got):\n%s", diff)
			}
		})
	}
}
