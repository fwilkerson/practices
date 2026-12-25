package main

import (
	"bytes"
	"fmt"
	"regexp"
)

// rulesFile holds the project's own rules, those that no check holds.
const rulesFile = "docs/practices.md"

// rulesSource is a rulesFile with no rule in it yet. Its verb takes the module's name.
const rulesSource = `# Practices

How Go code is written and judged in %s, where no check holds the rule.

## Traps

A trap is a mistake that the compiler, the tests and the linters all pass. Each trap here names the doc that holds its
fact. There is none yet.
`

// instructionsFile is what Claude Code loads into each session in the project.
const instructionsFile = "CLAUDE.md"

// instructionsSource is a new instructionsFile. Its verb takes the module's name. It links to rulesFile, since
// repotest.Context fails on a line that imports a file.
const instructionsSource = `# %s

Read [docs/practices.md](docs/practices.md) before you write, change or review Go code here. It holds the rules that no
check holds. To run the checks, run go test . at the root. Each failure names its fix.
`

// instructAgents writes instructionsFile, or asks the owner of one to name rulesFile there.
func (p project) instructAgents() error {
	held, err := p.read(instructionsFile)
	if err != nil {
		return err
	}

	if held == nil {
		name, err := p.name()
		if err != nil {
			return err
		}

		return p.write(instructionsFile, fmt.Appendf(nil, instructionsSource, name))
	}

	if !bytes.Contains(held, []byte(rulesFile)) {
		fmt.Fprintf(p.out, "tell agents in %s to read %s before they write Go code\n", instructionsFile, rulesFile)
	}

	return nil
}

// refuseGoneHook refuses the hooks that adopt wrote before v0.13.0. Once go.mod lacks the tool, go tool agentcheck
// exits 2, and Claude Code then blocks each edit and each shell command.
func (p project) refuseGoneHook() error {
	const settingsFile = ".claude/settings.json"
	// A hook reads "command": "cd \"$CLAUDE_PROJECT_DIR\" && go tool agentcheck". A permission such as
	// "Bash(go tool agentcheck:*)" blocks nothing.
	hook := regexp.MustCompile(`"command"\s*:\s*"(\\.|[^"\\])*go tool agentcheck`)
	held, err := p.read(settingsFile)
	if err != nil || !hook.Match(held) {
		return err
	}

	return fmt.Errorf("%s has hooks that run go tool agentcheck, and this version has no such command: delete those "+
		"hooks first", settingsFile)
}

// startDocs writes the README.md and the rulesFile that the root tests read, where the project has none.
func (p project) startDocs() error {
	name, err := p.name()
	if err != nil {
		return err
	}

	if err := p.writeIfAbsent("README.md", []byte("# "+name+"\n")); err != nil {
		return err
	}

	return p.writeIfAbsent(rulesFile, fmt.Appendf(nil, rulesSource, name))
}
