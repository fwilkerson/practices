// Package practices_test holds this repository to its own repotest checks, and to go get's rules for a module's files.
package practices_test

import (
	"testing"

	"golang.org/x/mod/zip"

	"github.com/fwilkerson/practices/repotest"
)

func TestCommands(t *testing.T) { repotest.Commands(t) }

func TestContext(t *testing.T) { repotest.Context(t, map[string]int{"CLAUDE.md": 150}) }

func TestDead(t *testing.T) { repotest.Dead(t) }

// TestFetch fails on a file that go get refuses, such as one whose name holds a quote. A project then cannot
// require the release that holds the file.
func TestFetch(t *testing.T) {
	if _, err := zip.CheckDir("."); err != nil {
		t.Errorf("go get would refuse this module: %v. Rename each file that the error names.", err)
	}
}

func TestHealth(t *testing.T) { repotest.Health(t, nil) }
func TestLinks(t *testing.T)  { repotest.Links(t, "README.md") }
func TestModern(t *testing.T) { repotest.Modern(t) }
func TestNames(t *testing.T)  { repotest.Names(t, "README.md") }
func TestParams(t *testing.T) { repotest.Params(t) }
func TestShown(t *testing.T)  { repotest.Shown(t, nil) }
func TestStyle(t *testing.T)  { repotest.Style(t, "README.md") }
