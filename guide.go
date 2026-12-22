// Package practices holds [Guide], the text of Writing and Judging a Go API. It is the rules a project's Go code is
// written and judged by.
//
// To read the guide, run go tool guide. To copy it into a project, with tests that hold the code to it, run adopt.
// Neither needs an import:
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
// The guide is built into the package. So an import, like go tool guide, gives you the text of the module version that
// your go.mod names.
package practices

import _ "embed"

// Guide is the whole of guide.md, Writing and Judging a Go API, as Markdown.
//
//go:embed guide.md
var Guide string
