package repotest

import (
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/claim"
	"github.com/fwilkerson/practices/internal/prose"
)

// linkTarget finds docs/guide.md in [the guide](docs/guide.md "a title"), and my plan.md in [the plan](<my plan.md>).
var linkTarget = regexp.MustCompile(`\]\((?:<([^<>]+)>|([^)\s]+))`)

// fileImport finds the @ of "Read @docs/guide.md", and none in dev@example.com.
var fileImport = regexp.MustCompile("(^|\\s)@[~./\\w]")

// codeSpan finds a code span, between one, two or three backticks. A span may start on one line and end on another. It
// also finds the escaped backtick \`, which opens no span.
var codeSpan = regexp.MustCompile("(?s)\\\\`|```.+?```|``.+?``|`[^`]*`")

var (
	heading = regexp.MustCompile(`^[\s>]*#{1,6}\s`)

	// blockStart matches a blank line, a list item, a heading and a table row, each also in a quote such as "> - a".
	blockStart = regexp.MustCompile(`^[\s>]*($|[-*+]\s|\d+[.)]\s|#{1,6}\s|\|)`)
)

type doc struct{ path, text string }

// Context fails t when a file that Claude Code loads into every session, such as CLAUDE.md, is too long or imports
// another file. limits maps the path of each file to the most words it may hold:
//
//	repotest.Context(t, map[string]int{"CLAUDE.md": 300})
//
// The words of a code block count too. An import is a word such as @docs/guide.md, outside a code span or a fenced
// code block.
func Context(t testing.TB, limits map[string]int) {
	t.Helper()
	for _, d := range read(t, slices.Sorted(maps.Keys(limits))) {
		for i, line := range withoutCode(d.text) {
			if fileImport.MatchString(line) {
				t.Errorf("%s:%d: the line imports a file into every session. Name the file in words, for the agent "+
					"that needs it to read.", d.path, i+1)
			}
		}

		if words := len(strings.Fields(d.text)); words > limits[d.path] {
			t.Errorf("%s holds %d words, over %d. Every session loads each one, so move what one agent needs into "+
				"that agent's file. Only the repository's owner raises the limit.", d.path, words, limits[d.path])
		}
	}
}

// Links fails t for each link in your Markdown files that points to a missing file. Each of docs is a path or a glob,
// such as "README.md" or ".claude/agents/*.md", and must match a file.
//
// A link to /docs/guide.md points to docs/guide.md at the root of the repository. Links skips a URL, and a link in a
// code span or a fenced code block. In a link to guide.md#rules, it checks the file and not the heading.
func Links(t testing.TB, docs ...string) {
	t.Helper()
	for _, d := range readDocs(t, docs) {
		for i, line := range withoutCode(d.text) {
			for _, m := range linkTarget.FindAllStringSubmatch(line, -1) {
				if target := m[1] + m[2]; isBroken(d.path, target) {
					t.Errorf("%s:%d: the link to %s names no file. Fix the path, or drop the link.",
						d.path, i+1, target)
				}
			}
		}
	}
}

// fromRoot turns /docs/guide.md into docs/guide.md, since the tests run at the root of the repository.
func fromRoot(path string) string { return filepath.Join(".", path) }

func isBroken(docPath, target string) bool {
	path, _, _ := strings.Cut(target, "#")
	isURL := strings.Contains(path, ":")
	if path == "" || isURL {
		return false
	}

	// A link may write a space as %20. A path with a lone %, as in 100%.md, stands as it is.
	if plain, err := url.PathUnescape(path); err == nil {
		path = plain
	}

	file := filepath.Join(filepath.Dir(docPath), path)
	if strings.HasPrefix(path, "/") {
		file = fromRoot(path)
	}

	_, err := os.Stat(file)
	return err != nil
}

func read(t testing.TB, paths []string) []doc {
	t.Helper()
	var docs []doc
	for _, path := range paths {
		text, err := os.ReadFile(fromRoot(path))
		claim.Must(t, err)

		docs = append(docs, doc{path, string(text)})
	}

	return docs
}

// readDocs fails t for a pattern that matches no file, or a misspelled path would pass every check.
func readDocs(t testing.TB, patterns []string) []doc {
	t.Helper()
	var docs []doc
	for _, pattern := range patterns {
		paths, _ := filepath.Glob(fromRoot(pattern))
		if len(paths) == 0 {
			t.Fatalf("%s matches no file. Fix the path, or drop it from the test.", pattern)
		}

		docs = append(docs, read(t, paths)...)
	}

	return docs
}

// unfenced returns the lines of a Markdown text, and "" in place of each line of a fenced code block.
func unfenced(text string) []string {
	lines := strings.Split(text, "\n")
	var fence prose.Fence
	for i, line := range lines {
		if fence.Holds(line) {
			lines[i] = ""
		}
	}

	return lines
}

// withoutCode returns the lines of a Markdown text without its code spans, and "" in place of each line of a fenced
// code block.
func withoutCode(text string) []string {
	lines := unfenced(text)
	start := 0
	for i, line := range lines {
		next := "" // The end of the text ends a block, as a blank line does.
		if i+1 < len(lines) {
			next = lines[i+1]
		}

		if !heading.MatchString(line) && !blockStart.MatchString(next) {
			continue
		}

		// No code span goes past its block, so a lone backtick in one list item must not pair with one in the next.
		block := lines[start : i+1]
		plain := codeSpan.ReplaceAllStringFunc(strings.Join(block, "\n"), func(span string) string {
			// Keep the line ends, so that a failure names the right line.
			return strings.Repeat("\n", strings.Count(span, "\n"))
		})

		copy(block, strings.Split(plain, "\n"))
		start = i + 1
	}

	return lines
}
