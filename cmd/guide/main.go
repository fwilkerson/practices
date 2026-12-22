// Command guide prints Writing and Judging a Go API, the rules a project's Go code is written and judged by:
//
//	$ go tool guide
//	# Writing and Judging a Go API
//
//	The rules a project's Go code is written and judged by. ...
//
// Save a copy in your project, so its reviewers and agents can read the rules by a path:
//
//	$ go tool guide > docs/guide.md
//
// The guide is Markdown, and is built into the command. So you always get the guide of the module version that your
// go.mod names. Save the copy again after you upgrade the module. In a test, repotest.Guide fails while the copy
// differs from the guide.
package main

import (
	"fmt"

	"github.com/fwilkerson/practices"
)

func main() {
	fmt.Print(practices.Guide)
}
