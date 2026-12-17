package practices_test

import (
	"testing"

	"github.com/fwilkerson/practices/repotest"
)

func TestOutside(t *testing.T) { repotest.Outside(t, outside) }

// outside lists the modules that each package may import, by the package's path within this module. Each module here
// reaches every project that requires this one.
var outside = map[string][]string{
	// Diff shows how two values differ.
	"claim": {"github.com/google/go-cmp"},
}
