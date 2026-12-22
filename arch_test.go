package practices_test

import (
	"testing"

	"github.com/fwilkerson/practices/repotest"
)

func TestOutside(t *testing.T) { repotest.Outside(t, outside) }

// outside lists the modules that each package may import, by the package's path within this module. Each module here
// reaches every project that requires this one.
var outside = map[string][]string{
	// Page reads HTML.
	"capture": {"golang.org/x/net"},
	// Diff shows how two values differ.
	"claim": {"github.com/google/go-cmp"},
	// CheckFilePath is go get's rule for a file's name. A test holds each capture's name to it.
	"internal/prose": {"golang.org/x/mod"},
	// CheckDir lists each file of this module that go get refuses. TestFetch fails on one.
	".": {"golang.org/x/mod"},
}
