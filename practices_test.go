// Package practices_test holds this repository to its own repotest checks, and to go get's rules for a module's files.
package practices_test

import (
	"testing"

	"golang.org/x/mod/zip"

	"github.com/fwilkerson/practices/claim"
	"github.com/fwilkerson/practices/repotest"
)

func TestStyle(t *testing.T)  { repotest.Style(t, "README.md", "guide.md", "prose.md") }
func TestModern(t *testing.T) { repotest.Modern(t) }
func TestGuide(t *testing.T)  { repotest.Guide(t, "guide.md") }
func TestProse(t *testing.T)  { repotest.ProseAgent(t) }
func TestNames(t *testing.T)  { repotest.Names(t, "README.md") }
func TestLinks(t *testing.T)  { repotest.Links(t, "README.md") }
func TestHealth(t *testing.T) { repotest.Health(t, nil) }
func TestAgent(t *testing.T)  { repotest.AgentCheck(t) }
func TestDead(t *testing.T)   { repotest.Dead(t) }
func TestParams(t *testing.T) { repotest.Params(t) }
func TestShown(t *testing.T)  { repotest.Shown(t, unshown) }

// TestFetch fails on a file that go get refuses, such as one whose name holds a quote. A project then cannot
// require the release that holds the file.
func TestFetch(t *testing.T) {
	files, err := zip.CheckDir(".")
	claim.Must(t, err)

	if err := files.Err(); err != nil {
		t.Errorf("go get would refuse this module: %v. Rename each file that the error names.", err)
	}
}

// unshown is the count of messages in each file that no capture holds. Inspect needs a licensed GoLand, which CI
// lacks, so no test runs it.
var unshown = map[string]int{"cmd/inspect/main.go": 2}
