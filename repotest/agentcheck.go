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

// hook is one entry of a hook event in .claude/settings.json.
type hook struct {
	Matcher string        `json:"matcher,omitempty"`
	Hooks   []hookCommand `json:"hooks"`
}

type hookCommand struct {
	Type          string `json:"type"`
	Command       string `json:"command"`
	StatusMessage string `json:"statusMessage,omitempty"`
}

// agentHooks returns the entry that runs go tool agentcheck with checks, for each hook event that agentcheck serves.
func agentHooks(checks []string) map[string]hook {
	command := `cd "$CLAUDE_PROJECT_DIR" && go tool agentcheck`
	if len(checks) > 0 {
		command += " -- '" + strings.Join(checks, "' '") + "'"
	}

	call := func(status string) hook {
		return hook{Matcher: "Edit|Write|Bash|REPL|mcp__goland__.*", Hooks: []hookCommand{{"command", command, status}}}
	}

	return map[string]hook{
		"PreToolUse":         call(""),
		"PostToolUse":        call("Checking the Go files the call changed"),
		"PostToolUseFailure": call("Checking the Go files the call changed"),
		"Stop":               {Hooks: []hookCommand{{"command", command, "Checking the repository's Go files"}}},
	}
}

// missingHooks returns what AgentCheck reports for the settings under root, or "" when they hold every entry.
func missingHooks(root string, checks []string) (string, error) {
	var settings struct {
		Hooks map[string][]hook `json:"hooks"`
	}

	data, err := os.ReadFile(filepath.Join(root, ".claude", "settings.json"))
	if err == nil {
		err = json.Unmarshal(data, &settings)
	}

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf(".claude/settings.json: %w", err)
	}

	want := agentHooks(checks)
	missing := map[string][]hook{}
	for event, entry := range want {
		if !slices.ContainsFunc(settings.Hooks[event], func(h hook) bool { return reflect.DeepEqual(h, entry) }) {
			missing[event] = []hook{entry}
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
		"so an agent learns which rules each tool call broke:\n%s", events, entries.String()), nil
}
