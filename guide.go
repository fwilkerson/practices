// Package practices holds the text of two Markdown files. [Guide] is Writing and Judging a Go API, the rules a
// project's Go code is written and judged by. [ProseAgent] is an agent for Claude Code that judges comments, docs and
// the text a program shows.
//
// To read the guide, run go tool guide. To copy both files into a project, with tests that hold its code to the guide,
// run adopt. Neither needs an import:
//
//	$ go tool guide
//	# Writing and Judging a Go API
//
//	The rules a project's Go code is written and judged by. ...
//
//	$ go run github.com/fwilkerson/practices/cmd/adopt@latest
//
// Import the package when your own program needs the text, such as to write the guide to a file:
//
//	err := os.WriteFile("docs/guide.md", []byte(practices.Guide), 0o644)
//
// Both files are built into the package. So an import, like go tool guide, gives you the text of the module version
// that your go.mod names.
package practices

import (
	_ "embed"
	"strings"
)

// Guide is the whole of guide.md, Writing and Judging a Go API, as Markdown.
//
//go:embed guide.md
var Guide string

// ProseAgent is the whole of prose.md, an agent for Claude Code. The agent judges a comment, a doc and the text a
// program shows, each as its reader. Claude Code loads the agent from .claude/agents/prose.md in a project.
//
// A project can add rules of its own to its copy, below the last line of ProseAgent, which is [ProseMark].
//
//go:embed prose.md
var ProseAgent string

// ProseMark is the last line of [ProseAgent], without its line break. In a project's copy of the agent, ProseMark
// separates the agent's text from the project's own rules. Cut the copy there to get the rules:
//
//	_, rules, found := strings.Cut(projectCopy, practices.ProseMark)
//
// The line is a Markdown comment, <!-- ... -->. It stays the same in every version of this module, since cmd/adopt and
// go tool prose find a project's rules by it.
var ProseMark = strings.TrimSpace(ProseAgent[strings.LastIndex(ProseAgent, "<!--"):])
