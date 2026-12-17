package repotest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/claim"
	"github.com/fwilkerson/practices/internal/agenthook"
)

// AgentCheck fails t while .claude/settings.json lacks an entry that runs go tool agentcheck for a hook event. checks
// lists the project's own checks, each a command line that agentcheck runs on the changed Go files. The project's
// go.mod names agentcheck in its tool lines. Its message prints the entries to add.
func AgentCheck(t testing.TB, checks ...string) {
	t.Helper()
	missing, err := missingHooks(".", checks)
	claim.Must(t, err)

	if missing != "" {
		t.Error(missing)
	}
}

// missingHooks returns what AgentCheck reports for the settings under root, or "" when they hold every entry.
func missingHooks(root string, checks []string) (string, error) {
	var settings struct {
		Hooks map[string][]agenthook.Entry `json:"hooks"`
	}

	data, err := os.ReadFile(filepath.Join(root, ".claude", "settings.json"))
	if err == nil {
		err = json.Unmarshal(data, &settings)
	}

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf(".claude/settings.json: %w", err)
	}

	want := agenthook.Entries(checks)
	missing := map[string][]agenthook.Entry{}
	for event, entry := range want {
		same := func(h agenthook.Entry) bool { return reflect.DeepEqual(h, entry) }
		if !slices.ContainsFunc(settings.Hooks[event], same) {
			missing[event] = []agenthook.Entry{entry}
		}
	}

	if len(missing) == 0 {
		return "", nil
	}

	var entries bytes.Buffer
	enc := json.NewEncoder(&entries)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(map[string]any{"hooks": missing}); err != nil {
		return "", err
	}

	events := strings.Join(slices.Sorted(maps.Keys(missing)), ", ")
	return fmt.Sprintf(".claude/settings.json runs no go tool agentcheck for %s. Add these entries to its hooks, "+
		"in place of any that runs it now. An agent then learns which rules each tool call broke:\n%s", events,
		entries.String()), nil
}
