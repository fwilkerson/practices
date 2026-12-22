package repotest

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/capture"
	"github.com/fwilkerson/practices/claim"
	"github.com/fwilkerson/practices/internal/agenthook"
)

// TestMissingHooks plants a .claude/settings.json in a scratch repository, and reads which hook events it leaves
// without agentcheck.
func TestMissingHooks(t *testing.T) {
	complete := settingsWith(t, agenthook.Entries(nil))
	withLayout := settingsWith(t, agenthook.Entries([]string{"go tool layout -l"}))
	for name, tc := range map[string]struct {
		settings string
		checks   []string
		want     string
	}{
		"no settings":           {want: "for PostToolUse, PostToolUseFailure, PreToolUse, Stop."},
		"every entry":           {settings: complete},
		"every entry and more":  {settings: strings.Replace(complete, `"hooks":{`, `"hooks":{"Notification":[],`, 1)},
		"a project's own check": {settings: withLayout, checks: []string{"go tool layout -l"}},
		"a check it lacks":      {settings: complete, checks: []string{"go tool layout -l"}, want: "-- 'go tool layout -l'"},
		"no Stop": {
			settings: strings.Replace(complete, `"Stop"`, `"Off"`, 1),
			want:     "runs no go tool agentcheck for Stop.",
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if tc.settings != "" {
				write(t, root, ".claude/settings.json", tc.settings)
			}

			t.Chdir(root)
			got := strings.Join(failures(func(t testing.TB) { AgentCheck(t, tc.checks...) }), "\n")
			if got != "" {
				capture.Text(t, name, got)
			}

			switch {
			case tc.want == "" && got != "":
				t.Errorf("AgentCheck reported %q, want nothing", got)
			case !strings.Contains(got, tc.want):
				t.Errorf("AgentCheck reported %q, want %q", got, tc.want)
			}
		})
	}
}

// TestMissingHooksNoJSON reads a .claude/settings.json that is no JSON.
func TestMissingHooksNoJSON(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".claude/settings.json", "{")
	t.Chdir(root)

	got := failures(func(t testing.TB) { AgentCheck(t) })
	if len(got) != 1 {
		t.Fatalf("AgentCheck reported %q, want one problem for settings that are no JSON", got)
	}

	capture.Text(t, "settings that are no JSON", got[0])
}

// settingsWith returns a .claude/settings.json that holds hooks, one entry for each event.
func settingsWith(t *testing.T, hooks map[string]agenthook.Entry) string {
	entries := map[string][]agenthook.Entry{}
	for event, h := range hooks {
		entries[event] = []agenthook.Entry{h}
	}

	data, err := json.Marshal(map[string]any{"hooks": entries})
	claim.Must(t, err)
	return string(data)
}
