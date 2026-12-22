// Package prose reads the text of a module's docs and captures. A capture is a file that package capture writes, with
// what a test saw the program show its user. Package prose also finds each message that no capture holds:
//
//	for line, text := range prose.Text("README.md", src) {
//		// line 12, "The rest runs in one process."
//	}
//
//	unshown, err := prose.Unshown(".")
//	// unshown[0] is {Path: "order/order.go", Line: 31, Text: "no order %d", Format: true}
package prose

import (
	"io/fs"
	"path/filepath"
	"strings"
)

// walk calls visit with the path of each file under root, or with root alone when it is a file. It skips vendor, and
// each directory whose name starts with . or _. It enters testdata, which holds the captures.
func walk(root string, visit func(path string) error) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case !d.IsDir():
			return visit(path)
		case path == root:
			return nil
		case strings.HasPrefix(d.Name(), "."), strings.HasPrefix(d.Name(), "_"), d.Name() == "vendor":
			return filepath.SkipDir
		}

		return nil
	})
}

// words is s with each run of space made one space, so a message matches a capture that wraps it.
func words(s string) string { return strings.Join(strings.Fields(s), " ") }
