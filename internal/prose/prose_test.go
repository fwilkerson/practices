package prose

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/claim"
	"github.com/fwilkerson/practices/internal/style"
)

func TestCaptures(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{"shop/testdata/shown/TestShop/a_case.txtar", "shop/testdata/shown/notes.md",
		"testdata/x.txtar", ".dot/testdata/shown/TestShop.txtar", "vendor/x/testdata/shown/TestShop.txtar"} {
		write(t, root, path, "x\n")
	}

	got, err := Captures(root)
	claim.Must(t, err)
	if want := []string{filepath.Join(root, "shop/testdata/shown/TestShop/a_case.txtar")}; !slices.Equal(got, want) {
		t.Errorf("Captures = %q, want %q", got, want)
	}
}

func TestStale(t *testing.T) {
	root := t.TempDir()
	write(t, root, "shop_test.go", "package shop\n\nfunc TestRun(t *testing.T) {}\n")
	for _, name := range []string{"TestRun", "TestRun/a_case", "TestGone"} {
		write(t, root, "testdata/shown/"+name+".txtar", "x\n")
	}

	stale, err := Stale(root)
	claim.Must(t, err)
	if want := filepath.Join(root, "testdata/shown/TestGone.txtar"); len(stale) != 1 || stale[0] != want {
		t.Errorf("Stale = %q, want %q", stale, want)
	}
}

func TestText(t *testing.T) {
	words := func(n int) string { return strings.Repeat("word ", n) }
	for name, tc := range map[string]struct {
		path, src string
		want      []int
	}{
		"a sentence over two lines of a paragraph": {"doc.md", "# Head\n\n" + words(13) + "\n" + words(13) + "end.\n", []int{3}},
		"a paragraph of two sentences":             {"doc.md", words(13) + "end.\n" + words(13) + "end.\n", nil},
		"a list item, without its mark":            {"doc.md", "- " + words(24) + "end.\n- " + words(25) + "end.\n", []int{2}},
		"a code span is one word":                  {"doc.md", words(23) + "`go tool style -l` end.\n", nil},
		"a link's target is no word":               {"doc.md", words(22) + "[the guide](guide.md \"a title\") end.\n", nil},
		"a heading ends a sentence":                {"doc.md", words(13) + "\n# " + words(13) + "\n" + words(13) + "\n", nil},
		"a code block and a table are no text":     {"doc.md", "```\n" + words(30) + "\n```\n\n| " + words(30) + " |\n", nil},
		"a front matter is no text":                {"doc.md", "---\nname: " + words(30) + "\n---\n" + words(26) + "\n", []int{4}},
		"an indented code block is no text":        {"doc.md", "Text.\n\n    " + words(30) + "\n", nil},
		"an indented paragraph of a list item":     {"doc.md", "- item\n\n    " + words(26) + "\n", []int{3}},
		"a comment over two lines is no text":      {"doc.md", "<!-- " + words(30) + "\n" + words(30) + "-->\n" + words(26) + "\n", []int{3}},
		"a line of a capture":                      {"testdata/shown/TestShop.txtar", "TestShop shows each state below.\n-- a state --\n" + words(26) + "\n", []int{3}},
		"two clauses of a capture's line":          {"testdata/shown/TestShop.txtar", "TestShop shows each state below.\n-- a state --\n" + words(13) + "end: " + words(13) + "end; " + words(13) + "\n", nil},
		"a long clause of a capture's line":        {"testdata/shown/TestShop.txtar", "TestShop shows each state below.\n-- a state --\n" + "shop: " + words(26) + "\n", []int{3}},
		"a colon inside a word of a capture":       {"testdata/shown/TestShop.txtar", "TestShop shows each state below.\n-- a state --\n" + words(13) + "at 12:30 " + words(13) + "\n", []int{3}},
		"two lines of a capture":                   {"testdata/shown/TestShop.txtar", "TestShop shows each state below.\n-- a state --\n" + words(13) + "\n" + words(13) + "\n", nil},
	} {
		var got []int
		for _, p := range style.LongSentences(Text(tc.path, []byte(tc.src)), "long") {
			got = append(got, p.Line)
		}

		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: long sentences start on lines %v, want %v", name, got, tc.want)
		}
	}
}

func TestUnshown(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/shop\n\ngo 1.27\n")
	write(t, root, "shop.go", `package shop

import (
	"errors"
	"fmt"
)

const refused = "the restaurant refused your order"

type problem struct{ msg string }

func Show(p problem) { fmt.Println(p.msg) }

func fail(format string, args ...any) error { return fmt.Errorf("shop: "+format, args...) }

func Run(id int, name string) error {
	say := func(s string) { fmt.Print(s) }
	say("closed today")
	Show(problem{msg: "no courier came"})
	fmt.Println(refused)
	fmt.Println("hello, " + name + "!")
	fmt.Println("%d%%", 3) //prose:internal
	//prose:internal
	_ = errors.New("an internal error")
	_ = fmt.Sprintf("%s/%d", name, id)
	_ = fmt.Appendf(nil, "file content %d", id)
	return fail("no order %d", id)
}
`)
	write(t, root, "shop_test.go", "package shop\n\nimport \"fmt\"\n\nfunc ExampleRun() { fmt.Println(\"a test\") }\n")
	texts := func() []string {
		unshown, err := Unshown(root)
		claim.Must(t, err)

		var got []string
		for _, l := range unshown {
			got = append(got, fmt.Sprintf("%s:%d %q", l.Path, l.Line, l.Text))
		}

		return got
	}

	want := []string{
		`shop.go:8 "the restaurant refused your order"`, `shop.go:14 "shop: %v"`, `shop.go:18 "closed today"`,
		`shop.go:19 "no courier came"`, `shop.go:21 "hello, %v!"`, `shop.go:27 "no order %d"`,
	}
	if diff := claim.Diff(want, texts()); diff != "" {
		t.Errorf("the literals with no capture at all differ (-want +got):\n%s", diff)
	}

	write(t, root, "testdata/shown/TestRun.txtar", "TestRun shows each state below.\n-- a refusal --\n"+
		"shop: no order\n  42\nthe restaurant refused your order\n")

	if diff := claim.Diff(want[2:5], texts()); diff != "" {
		t.Errorf("the literals no capture holds differ (-want +got):\n%s", diff)
	}
}

// A module may hold a func that no name reaches, and code that calls C. Unshown once failed on each.
func TestUnshownReadsEachModule(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"a func assigned to the blank name": {
			"shop.go": "package shop\n\nimport \"errors\"\n\nfunc Run() error {\n\t_ = func() {}\n\treturn errors.New(\"closed today\")\n}\n",
		},
		"a func in a file that imports C": {
			"c.go":    "package shop\n\n// int one(void) { return 1; }\nimport \"C\"\n\nfunc one() int { return int(C.one()) }\n",
			"shop.go": "package shop\n\nimport \"errors\"\n\nfunc Run() (int, error) { return one(), errors.New(\"closed today\") }\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "go.mod", "module example.com/shop\n\ngo 1.27\n")
			for path, src := range files {
				write(t, root, path, src)
			}

			got, err := Unshown(root)
			claim.Must(t, err)
			if len(got) != 1 || got[0].Text != "closed today" {
				t.Errorf("Unshown = %v; want the message \"closed today\" alone", got)
			}
		})
	}
}

func write(t *testing.T, root, path, body string) {
	t.Helper()
	path = filepath.Join(root, path)
	claim.Must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	claim.Must(t, os.WriteFile(path, []byte(body), 0o644))
}
