// Package practices holds the guide, Writing and Judging a Go API, as Markdown. A project prints the guide with a
// command, at the version of this module that the project's go.mod names:
//
//	$ go tool guide
//	# Writing and Judging a Go API
//
//	The rules a project's Go code is written and judged by. ...
//
// It also holds an agent for Claude Code that judges each kind of text as its reader, which cmd/adopt writes into a
// project.
package practices

import (
	_ "embed"
	"strings"
)

// Guide is guide.md, Writing and Judging a Go API, as Markdown.
//
//go:embed guide.md
var Guide string

// ProseAgent is prose.md, an agent for Claude Code that judges a comment, a doc and the text a program shows, each as
// its reader. It ends with ProseMark.
//
//go:embed prose.md
var ProseAgent string

// ProseMark is the last line of ProseAgent, a comment line. A project's copy of the agent holds the project's own rules
// below that line. The line never changes, since cmd/adopt and go tool prose find those rules by it.
var ProseMark = strings.TrimSpace(ProseAgent[strings.LastIndex(ProseAgent, "<!--"):])
