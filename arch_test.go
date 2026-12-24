package practices_test

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/claim"
	"github.com/fwilkerson/practices/internal/style"
	"github.com/fwilkerson/practices/repotest"
)

// outside lists the modules that each package may import, by the package's path within this module. Each module here
// reaches every project that requires this one.
var outside = map[string][]string{
	// Page reads HTML.
	"capture": {"golang.org/x/net"},
	// Diff shows how two values differ.
	"claim": {"github.com/google/go-cmp"},
	// The tokenizer finds the comments of an HTML file, and the text of its <script> and <style> elements.
	"cmd/size": {"golang.org/x/net/html"},
	// CheckFilePath is go get's rule for a file's name. A test holds each capture's name to it.
	"internal/prose": {"golang.org/x/mod"},
	// CheckDir lists each file of this module that go get refuses. TestFetch fails on one.
	".": {"golang.org/x/mod"},
}

// TestGoCommands fails when a check of repotest, or a package that the check uses, starts a command without package
// gocmd. Package gocmd passes on go test's -trimpath.
func TestGoCommands(t *testing.T) {
	for _, dir := range []string{"repotest", "internal/prose", "internal/style"} {
		claim.Must(t, style.Walk(dir, func(path string, src []byte) error {
			if !strings.HasSuffix(path, "_test.go") && bytes.Contains(src, []byte(`"os/exec"`)) {
				t.Errorf("%s imports os/exec, and a go command it starts loses go test's -trimpath. "+
					"Call gocmd.Command.", path)
			}

			return nil
		}))
	}
}

// TestGoFiles fails on a call of filepath.Glob with a pattern such as *.go, which also returns an editor's lock,
// .#order.go. It reads one line at a time, so it misses a pattern held in a variable, and a directory walk.
func TestGoFiles(t *testing.T) {
	glob := regexp.MustCompile(`filepath\.Glob\(.*\.go"`)
	claim.Must(t, style.Walk(".", func(path string, src []byte) error {
		if glob.Match(src) {
			t.Errorf("%s globs for Go files. Call style.Files, which leaves out those that go test ignores.", path)
		}

		return nil
	}))
}

// TestListsRoot fails where a test of a package below the root lists the root, such as with os.DirFS. The list holds
// .git, and each git command changes the time of .git, so go test would run the package again. TestListsRoot misses a
// root that a variable holds.
func TestListsRoot(t *testing.T) {
	list := regexp.MustCompile(`(DirFS|ReadDir|Open|Walk|WalkDir|Files)\(` +
		`("\.\.(/\.\.)*"[,)]|filepath\.Join\("\.\."(, "\.\.")*\))`)
	claim.Must(t, style.Walk(".", func(path string, src []byte) error {
		if list.Match(src) {
			t.Errorf("%s lists the repository's root, .git included, so each git command runs its tests again. "+
				"List the root as checkout in cmd/style does.", path)
		}

		return nil
	}))
}

func TestOutside(t *testing.T) { repotest.Outside(t, outside) }

func TestPositions(t *testing.T) {
	claim.Must(t, style.Walk(".", func(path string, src []byte) error {
		// The + keeps this file from holding the text that the test fails on.
		if bytes.Contains(src, []byte("fset"+".Position(")) {
			t.Errorf("%s calls Position, which a //line directive can send past the end of the file. "+
				"Call PositionFor(pos, false).", path)
		}

		return nil
	}))
}
