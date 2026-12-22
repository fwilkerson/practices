package prose

import (
	"regexp"
	"strings"
)

// openingFence matches ```go and ~~~, but not the code span ```a```.
var openingFence = regexp.MustCompile("^(?:(`{3,})[^`]*|(~{3,}).*)$")

// Fence tells which lines of a Markdown file are in a fenced code block. Give each line to [Fence.Holds], in order:
//
//	var fence prose.Fence
//	for _, line := range strings.Split(text, "\n") {
//		if !fence.Holds(line) {
//			fmt.Println(line)
//		}
//	}
type Fence struct {
	opening string // ``` or ~~~~, and empty outside a block
}

// Holds reports whether line is in a code block. The lines that open and close a block, such as ```go, are in it too.
func (f *Fence) Holds(line string) bool {
	line = strings.TrimSpace(line)
	if f.opening == "" {
		if m := openingFence.FindStringSubmatch(line); m != nil {
			f.opening = m[1] + m[2]
		}

		return f.opening != ""
	}

	// ````` closes a block that ``` opened, but ```go does not.
	if strings.HasPrefix(line, f.opening) && strings.Trim(line, f.opening[:1]) == "" {
		f.opening = ""
	}

	return true
}
