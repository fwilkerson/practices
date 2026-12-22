// Package agenthook holds the entries of .claude/settings.json that run go tool agentcheck. Command adopt writes them,
// and repotest.AgentCheck fails while one is missing.
package agenthook

import "strings"

// Run is the command line each entry holds, before a project's own checks.
const Run = "go tool agentcheck"

// Command is what an Entry runs.
type Command struct {
	Type          string `json:"type"`
	Command       string `json:"command"`
	StatusMessage string `json:"statusMessage,omitempty"`
}

// Entry is one entry of a hook event in .claude/settings.json.
type Entry struct {
	Matcher string    `json:"matcher,omitempty"`
	Hooks   []Command `json:"hooks"`
}

// Entries returns the entry that runs go tool agentcheck with checks, for each hook event that agentcheck serves.
// checks lists a project's own checks, each a command line.
func Entries(checks []string) map[string]Entry {
	command := `cd "$CLAUDE_PROJECT_DIR" && ` + Run
	if len(checks) > 0 {
		command += " -- '" + strings.Join(checks, "' '") + "'"
	}

	call := func(status string) Entry {
		return Entry{Matcher: "Edit|Write|Bash|REPL|mcp__goland__.*", Hooks: []Command{{"command", command, status}}}
	}

	return map[string]Entry{
		"PreToolUse":         call(""),
		"PostToolUse":        call("Checking the Go files the call changed"),
		"PostToolUseFailure": call("Checking the Go files the call changed"),
		"Stop":               {Hooks: []Command{{"command", command, "Checking the repository's Go files"}}},
	}
}
