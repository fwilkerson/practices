package repotest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/capture"
	"github.com/fwilkerson/practices/claim"
	"github.com/fwilkerson/practices/internal/prose"
)

// TestBrokenLinks plants one doc in a scratch repository. Each of its links is one that Links allows, but for the
// two on its last lines.
func TestBrokenLinks(t *testing.T) {
	root := t.TempDir()
	write(t, root, "README.md", "# Root\n")
	write(t, root, "docs/guide.md", "# Guide\n")
	write(t, root, "docs/order.md", `# Order

See [the guide](guide.md), [its rules](guide.md#rules), [the root](../README.md) and [the root again](/README.md).
A [URL](https://go.dev/doc), [mail](mailto:dev@example.com) and [an anchor](#order) are no paths.
`+"```text\n[a link in a code block](missing.md)\n```"+`
But [the plan](../notes/plan.md) names no file.
Neither does [a section](gone.md#rules).
`)

	t.Chdir(root)
	got := failures(func(t testing.TB) { Links(t, "docs/order.md") })

	want := []string{
		"docs/order.md:8: the link to ../notes/plan.md names no file. Fix the path, or drop the link.",
		"docs/order.md:9: the link to gone.md#rules names no file. Fix the path, or drop the link.",
	}
	if diff := claim.Diff(want, got); diff != "" {
		t.Errorf("Links' problems differ (-want +got):\n%s", diff)
	}

	capture.Text(t, "a doc with two links that name no file", strings.Join(got, "\n"))
}

// TestBrokenLinksNoDoc holds that a pattern that matches no file fails, so a misspelled path never passes.
func TestBrokenLinksNoDoc(t *testing.T) {
	t.Chdir(t.TempDir())
	got := failures(func(t testing.TB) { Links(t, "README.md") })
	if len(got) != 1 {
		t.Fatalf("Links reported %q, want one problem for a doc that does not exist", got)
	}

	capture.Text(t, "a doc that does not exist", got[0])
}

// TestFences holds that both of a doc's readers, Links and package prose, find the same fenced code blocks. Each
// link to gone.md but the last is in a block.
func TestFences(t *testing.T) {
	const link = "[x](gone.md)\n"
	for name, tc := range map[string]struct {
		doc  string
		want int // the line of the link that is outside a block
	}{
		"a one-line code span":        {"```a span```\n" + link, 2},
		"a fence of tildes":           {"~~~\n" + link + "```\n~~~\n" + link, 5},
		"three backticks within four": {"````md\n```\n" + link + "```\n" + link + "````\n" + link, 7},
		"a longer closing fence":      {"```\n" + link + "`````\n" + link, 4},
		"a closing fence has no word": {"```\n```go\n" + link + "```\n" + link, 5},
		"a fence in a list item":      {"- a\n\n    ```go\n    " + link + "    ```\n" + link, 6},
		"backticks after tildes":      {"~~~ a`b\n" + link + "~~~\n" + link, 4},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			write(t, ".", "a.md", tc.doc)
			want := []string{fmt.Sprintf("a.md:%d: the link to gone.md names no file. Fix the path, or drop the link.",
				tc.want)}
			if diff := claim.Diff(want, failures(func(t testing.TB) { Links(t, "a.md") })); diff != "" {
				t.Errorf("Links' problems differ (-want +got):\n%s", diff)
			}

			var got []int
			for n, text := range prose.Text("a.md", []byte(tc.doc)) {
				if text == "[x" {
					got = append(got, n)
				}
			}

			if diff := claim.Diff([]int{tc.want}, got); diff != "" {
				t.Errorf("the lines of the link in prose.Text differ (-want +got):\n%s", diff)
			}
		})
	}
}

// TestHeavyContext plants three instruction files. One is within its limit, one imports a file, and one is too long.
func TestHeavyContext(t *testing.T) {
	root := t.TempDir()
	write(t, root, "ok.md", "# Shop\n\nRun `@docs/guide.md` never loads, and dev@example.com is no import.\n")
	write(t, root, "imports.md", "# Shop\n\n@docs/guide.md\n\n"+"```text\n@a/code/block.md\n```\n")
	write(t, root, "long.md", "one two three four five six\n")

	t.Chdir(root)
	got := failures(func(t testing.TB) { Context(t, map[string]int{"ok.md": 20, "imports.md": 20, "long.md": 5}) })

	want := []string{
		"imports.md:3: the line imports a file into every session. Name the file in words, for the agent that needs " +
			"it to read.",
		"long.md holds 6 words, over 5. Every session loads each one, so move what one agent needs into that agent's " +
			"file. Only the repository's owner raises the limit.",
	}
	if diff := claim.Diff(want, got); diff != "" {
		t.Errorf("Context's problems differ (-want +got):\n%s", diff)
	}

	capture.Text(t, "a file that imports another, and a file over its limit", strings.Join(got, "\n"))
}

// TestLinkInCode holds that Links skips a link in a code span, and still checks each link beside or around one.
func TestLinkInCode(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, ".", "a.md", "`[x](a)`, ``[x](b)`` and `` ` [x](c) ``\n```[x](d)```\n`x` [x](e.md) `x`\n[`x`](f.md)\n")
	want := []string{
		"a.md:3: the link to e.md names no file. Fix the path, or drop the link.",
		"a.md:4: the link to f.md names no file. Fix the path, or drop the link.",
	}
	if diff := claim.Diff(want, failures(func(t testing.TB) { Links(t, "a.md") })); diff != "" {
		t.Errorf("Links' problems differ (-want +got):\n%s", diff)
	}
}

// TestLinkInWrappedCode wraps code spans over two lines. The span on lines 1 and 2 holds a link. The link on line 5
// stands between two spans.
func TestLinkInWrappedCode(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, ".", "a.md", "Write `see\n[x](gone.md)` for a link.\n\n"+
		"Run `go tool\nstyle` as [x](missing.md) and `y` say.\n"+
		"A lone ` in one paragraph\n\nhides no [x](lost.md) in the next, and no `code`.\n")
	want := []string{
		"a.md:5: the link to missing.md names no file. Fix the path, or drop the link.",
		"a.md:8: the link to lost.md names no file. Fix the path, or drop the link.",
	}
	if diff := claim.Diff(want, failures(func(t testing.TB) { Links(t, "a.md") })); diff != "" {
		t.Errorf("Links' problems differ (-want +got):\n%s", diff)
	}
}

// TestLinkTargets writes one file's path in each way that Markdown can, and a path in each way that names no file.
func TestLinkTargets(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, ".", "my plan.md", "# Plan\n")
	write(t, ".", "a#b.md", "# A\n")
	write(t, ".", "100%.md", "# All\n")
	write(t, ".", "a.md", "[x](my%20plan.md) [x](<my plan.md>) "+
		"[x](<my plan.md#a> \"Plan\") [x](a%23b.md) [x](100%.md)\n"+
		"[x](my%20list.md) [x](<my list.md>)\n")
	want := []string{
		"a.md:2: the link to my%20list.md names no file. Fix the path, or drop the link.",
		"a.md:2: the link to my list.md names no file. Fix the path, or drop the link.",
	}
	if diff := claim.Diff(want, failures(func(t testing.TB) { Links(t, "a.md") })); diff != "" {
		t.Errorf("Links' problems differ (-want +got):\n%s", diff)
	}
}

// TestLoneBacktick puts a backtick with no partner in the block above a link and an import. Neither may count as code.
func TestLoneBacktick(t *testing.T) {
	const live = "See [x](gone.md) and @a.md and `y`.\n"
	for name, doc := range map[string]string{
		"list items":          "- Press the ` key.\n- " + live,
		"numbered items":      "1. Press the ` key.\n2. " + live,
		"items in a quote":    "> - Press the ` key.\n> - " + live,
		"above a heading":     "Press the ` key.\n## " + live,
		"below a heading":     "## The ` key\n" + live,
		"table rows":          "| the ` key |\n| " + live,
		"a line of spaces":    "Press the ` key.\n  \n" + live,
		"CRLF line ends":      "Press the ` key.\r\n\r\n" + live,
		"an escaped backtick": "Press the \\` key.\n" + live,
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			write(t, ".", "a.md", doc)
			got := strings.Join(failures(func(t testing.TB) {
				Links(t, "a.md")
				Context(t, map[string]int{"a.md": 100})
			}), "\n")
			if !claim.Holds(strings.Contains(got, "link to gone.md"), strings.Contains(got, "imports a file")) {
				t.Errorf("Links and Context reported %q, want the link and the import", got)
			}
		})
	}
}
