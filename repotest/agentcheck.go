package repotest

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/claim"
	"github.com/fwilkerson/practices/internal/agenthook"
)

// AgentCheck fails t until .claude/settings.json has Claude Code run go tool agentcheck. An agent then learns which
// style rules it broke right after it edits a file. The failure prints the settings to add.
//
// checks are your project's own commands for agentcheck to run on the changed Go files, such as "go tool layout -l".
func AgentCheck(t testing.TB, checks ...string) {
	t.Helper()
	var settings struct {
		Hooks map[string][]agenthook.Entry `json:"hooks"`
	}

	data, err := os.ReadFile(".claude/settings.json")
	if err == nil {
		err = json.Unmarshal(data, &settings)
	}

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf(".claude/settings.json: %v", err)
	}

	missing := map[string][]agenthook.Entry{}
	for event, want := range agenthook.Entries(checks) {
		isWant := func(e agenthook.Entry) bool { return reflect.DeepEqual(e, want) }
		if !slices.ContainsFunc(settings.Hooks[event], isWant) {
			missing[event] = []agenthook.Entry{want}
		}
	}

	if len(missing) == 0 {
		return
	}

	// json.MarshalIndent would print the && of a command as \u0026\u0026.
	var entries strings.Builder
	enc := json.NewEncoder(&entries)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	claim.Must(t, enc.Encode(map[string]any{"hooks": missing}))

	events := strings.Join(slices.Sorted(maps.Keys(missing)), ", ")
	t.Errorf(".claude/settings.json runs no go tool agentcheck for %s. Add these entries to its hooks, "+
		"in place of any that runs it now. An agent then learns which rules each tool call broke:\n%s",
		events, &entries)
}
