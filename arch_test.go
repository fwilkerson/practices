package practices_test

import (
	"bytes"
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
