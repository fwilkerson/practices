package prose

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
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

// TestStale holds that Stale judges a capture by its top-level test alone. The source cannot settle which subtests run.
func TestStale(t *testing.T) {
	const oneTest = "package shop\n\nimport \"testing\"\n\n" +
		"func TestRun(t *testing.T) { t.Run(\"live\", func(*testing.T) {}) }\n"
	for name, tc := range map[string]struct {
		files map[string]string
		// captures are paths under testdata/shown of the directory shop.
		captures, want []string
	}{
		"a test that is gone": {
			files:    map[string]string{"shop/shop_test.go": oneTest},
			captures: []string{"TestGone.txtar", "TestGone/a_case.txtar", "TestGone/live.txtar", "TestRun.txtar"},
			want:     []string{"TestGone.txtar", "TestGone/a_case.txtar", "TestGone/live.txtar"},
		},
		"a subtest that a helper in another package names": {
			files: map[string]string{
				"kit/kit.go": "package kit\n\nimport \"testing\"\n\n" +
					"func Run(t *testing.T, node string, f func(*testing.T)) { t.Run(\"over-http\", f) }\n",
				"shop/shop_test.go": "package shop\n\nimport (\n\t\"testing\"\n\n\t\"example.com/shop/kit\"\n)\n\n" +
					"func TestMove(t *testing.T) { kit.Run(t, \"a node\", func(t *testing.T) {}) }\n",
			},
			captures: []string{"TestMove/over-http.txtar", "TestMove/over-http/a_case.txtar"},
		},
		"a subtest that no string names": {
			files:    map[string]string{"shop/shop_test.go": oneTest},
			captures: []string{"TestRun/gone.txtar", "TestRun/live.txtar", "TestRun/live/gone.txtar"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			for path, src := range tc.files {
				write(t, root, path, src)
			}

			for _, path := range tc.captures {
				write(t, root, "shop/testdata/shown/"+path, "x\n")
			}

			stale, err := Stale(root)
			claim.Must(t, err)

			var got []string
			for _, path := range stale {
				rel, err := filepath.Rel(filepath.Join(root, "shop/testdata/shown"), path)
				claim.Must(t, err)
				got = append(got, filepath.ToSlash(rel))
			}

			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Errorf("Stale = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestStaleDoc holds that the docs of Stale and of package prose leave a deleted subtest's capture to the developer.
func TestStaleDoc(t *testing.T) {
	for file, docOf := range map[string]func(*ast.File) string{
		"prose.go": func(f *ast.File) string { return f.Doc.Text() },
		"capture.go": func(f *ast.File) string {
			stale, _ := f.Scope.Lookup("Stale").Decl.(*ast.FuncDecl)
			return stale.Doc.Text()
		},
	} {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ParseComments)
		claim.Must(t, err)
		doc := strings.Join(strings.Fields(docOf(f)), " ")
		for _, want := range []string{"subtest", "not report", "by hand", "counts? as shown"} {
			if !regexp.MustCompile(want).MatchString(doc) {
				t.Errorf("the doc in %s lacks %q. Say that the capture of a deleted subtest is not reported, and to "+
					"delete that file by hand, since its messages still count as shown. The doc:\n%s", file, want, doc)
			}
		}

		if old := "whose test or subtest"; strings.Contains(doc, old) {
			t.Errorf("the doc in %s still says %q, want it to promise a report for a top-level test alone", file, old)
		}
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
		"a code span over two lines is one word":   {"doc.md", words(23) + "`go tool\nstyle -l`. " + words(25) + "\n", nil},
		"a code span over three lines":             {"doc.md", words(13) + "`go\ntool\nstyle` " + words(12) + "\n", []int{1}},
		"a span that ends hides no text":           {"doc.md", "Run `go tool\nstyle` " + words(30) + "then `go` now.\n", []int{1}},
		"a code span starts a sentence":            {"doc.md", "End.\n`go tool\nstyle` " + words(25) + "\n", []int{2}},
		"a backtick with no partner":               {"doc.md", "a ` " + words(24) + "\n\n" + words(13) + "` end.\n", []int{1}},
		"a backtick in the next list item":         {"doc.md", "- a ` " + words(24) + "\n- ` end.\n", []int{1}},
		"a comment after text is no text":          {"doc.md", "A row. <!-- " + words(30) + "-->\n" + words(24) + "end.\n", nil},
		"a comment after text, over three lines":   {"doc.md", words(13) + "<!-- a\nb\nc --> " + words(13) + "\n", []int{1}},
		"a comment in a code span is a word":       {"doc.md", "Write `<!--` " + words(24) + "`-->` end.\n", []int{1}},
		"a paragraph of a quote":                   {"doc.md", "> " + words(13) + "\n>\n> " + words(13) + "\n", nil},
		"a list in a quote":                        {"doc.md", "> - " + words(13) + "\n> - " + words(13) + "\n", nil},
		"a long sentence in a quote":               {"doc.md", "> " + words(13) + "\n> " + words(13) + "\n", []int{1}},
		"a code block in a quote":                  {"doc.md", "> ```sh\n> " + words(28) + "\n>\n> go run .\n> ```\n", nil},
		"a long sentence below a quoted block":     {"doc.md", "> ```yaml\n> a: 1\n>\n> b: 2\n> ```\n> " + words(30) + "then `x` end.\n", []int{6}},
		"a quoted block ends with its quote":       {"doc.md", "> ```\n> go run .\n\n" + words(26) + "\n", []int{4}},
		"a code span that holds a backtick":        {"doc.md", "Type `` ` `` first,\n" + words(30) + "\nthen `go` now.\n", []int{1}},
		"two backticks with no partner":            {"doc.md", "Type `` " + words(30) + "then `go` now.\n", []int{1}},
		"a comment after a code span's end":        {"doc.md", words(13) + "`go\nstyle` <!-- c -->\n" + words(14) + "end.\n", []int{1}},
		"a quoted line in a code block":            {"doc.md", "```\n> ```\n" + words(30) + "\n```\n", nil},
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

func TestUnshownFollowsEachMessage(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/shop\n\ngo 1.27\n")
	write(t, root, "menu/menu.go", `package menu

import "fmt"

type (
	Item  struct{ Name string }
	Order struct{ Name, Note string }
)

func Show(o Order) { fmt.Println(o.Note) }
`)
	write(t, root, "shop.go", `package shop

import (
	"fmt"

	"example.com/shop/menu"
)

var beans, extra = menu.Item{Name: "espresso beans"}, menu.Order{Name: "milk"}

type drink struct{ name string }

type problem struct{ name string }

func show(p problem) { fmt.Println(p.name) }

func Run(id int, hint string) error {
	_ = drink{name: "a latte"}
	show(problem{name: "no courier came"})
	menu.Show(menu.Order{Note: "sold out"})
	fmt.Println("cache miss") //prose:internal
	fmt.Println("closed today")
	return fmt.Errorf("no order %d: "+hint, id)
}
`)
	write(t, root, "testdata/shown/TestRun.txtar",
		"TestRun shows each state below.\n-- a refusal --\nno order 42: look again\n")

	unshown, err := Unshown(root)
	claim.Must(t, err)

	var got []string
	for _, l := range unshown {
		got = append(got, l.Text)
	}

	if diff := claim.Diff([]string{"no courier came", "sold out", "closed today"}, got); diff != "" {
		t.Errorf("the messages that no capture shows differ (-want +got):\n%s", diff)
	}
}

// A module may hold a func that no name reaches, and code that calls C. Unshown once failed on each.
func TestUnshownReadsEachModule(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"a func assigned to the blank name": {
			"shop.go": "package shop\n\nimport \"errors\"\n\nfunc Run() error {\n\t_ = func() {}\n\treturn errors.New(\"closed today\")\n}\n",
		},
		"a field of a type in a file that imports C": {
			"menu/menu.go": "package menu\n\n// int one(void) { return 1; }\nimport \"C\"\nimport \"fmt\"\n\ntype Order struct{ Note string }\n\nfunc Show(o Order) { fmt.Println(o.Note, C.one()) }\n",
			"shop.go":      "package shop\n\nimport \"example.com/shop/menu\"\n\nfunc Run() { menu.Show(menu.Order{Note: \"closed today\"}) }\n",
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
