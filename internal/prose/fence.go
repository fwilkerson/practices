package prose

import (
	"regexp"
	"strings"
)

// fenceStart matches the line that opens a fenced code block, and its first or second group is the fence. A line that
// holds another backtick after three is a code span, such as ```go vet```.
var fenceStart = regexp.MustCompile("^(?:(`{3,})[^`]*|(~{3,}).*)$")

// Fence finds the fenced code blocks of a Markdown file. The zero Fence is ready for the file's first line.
type Fence struct {
	open string // the fence that opened the block, or "" outside a block
}

// Holds reports whether line is in a fenced code block, or is a fence. Call it once for each line of the file, in
// order.
func (f *Fence) Holds(line string) bool {
	line = strings.TrimSpace(line)
	if f.open == "" {
		if m := fenceStart.FindStringSubmatch(line); m != nil {
			f.open = m[1] + m[2]
		}

		return f.open != ""
	}

	// A block ends at a fence of the same character that is as long or longer, with no word after it.
	if strings.HasPrefix(line, f.open) && strings.Trim(line, f.open[:1]) == "" {
		f.open = ""
	}

	return true
}
