// Package practices_test holds this repository to the rules its own commands check.
package practices_test

import (
	"testing"

	"github.com/fwilkerson/practices/repotest"
)

func TestStyle(t *testing.T)  { repotest.Style(t) }
func TestModern(t *testing.T) { repotest.Modern(t) }
func TestGuide(t *testing.T)  { repotest.Guide(t, "guide.md") }
func TestProse(t *testing.T)  { repotest.ProseAgent(t) }
func TestNames(t *testing.T)  { repotest.Names(t, "README.md") }
func TestLinks(t *testing.T)  { repotest.Links(t, "README.md") }
func TestHealth(t *testing.T) { repotest.Health(t, nil) }
func TestAgent(t *testing.T)  { repotest.AgentCheck(t) }
func TestDead(t *testing.T)   { repotest.Dead(t) }
func TestParams(t *testing.T) { repotest.Params(t) }
