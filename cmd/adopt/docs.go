package main

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"github.com/fwilkerson/practices"
)

// guideFile is the project's copy of the guide.
const guideFile = "docs/guide.md"

// rulesFile holds the project's own rules, which add to the guide.
const rulesFile = "docs/practices.md"

// rulesSource is a rulesFile with no rule in it yet. Its verb takes the module's name.
const rulesSource = `# Practices

How Go code is written and judged in %[1]s. [guide.md](guide.md) holds the rules that %[1]s shares with other projects,
and this file holds its own. A section with the name of one in the guide adds to that section. Where the two differ,
this file decides.

## Traps

A trap is a mistake that the compiler, the tests and the linters all pass. Each trap here names the doc that holds its
fact. There is none yet.
`

// instructionsFile is what Claude Code loads into each session in the project.
const instructionsFile = "CLAUDE.md"

// instructionsSource is a new instructionsFile. Its verb takes the module's name. It names the guide in words, since
// repotest.Context fails on a line that imports a file.
const instructionsSource = `# %s

Read [docs/guide.md](docs/guide.md) before you write, change or review Go code here. It says how the code is written and
judged. It is a copy of the practices module's guide, so never edit it. Then read
[docs/practices.md](docs/practices.md), which holds this project's own rules and decides where the two differ.
`

// instructAgents writes instructionsFile, or asks the owner of one to name guideFile there.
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

	if !bytes.Contains(held, []byte(guideFile)) {
		fmt.Fprintf(p.out, "tell agents in %s to read %s before they write Go code\n", instructionsFile, guideFile)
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

func (p project) refuseOwnGuide() error {
	held, err := p.read(guideFile)
	if err != nil || held == nil {
		return err
	}

	title, _, _ := strings.Cut(practices.Guide, "\n")
	if !strings.HasPrefix(string(held), title+"\n") {
		return fmt.Errorf("%s is the project's own, and adopt writes the guide there: move it first", guideFile)
	}

	return nil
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

func (p project) updateGuide() error { return p.writeIfChanged(guideFile, []byte(practices.Guide)) }
