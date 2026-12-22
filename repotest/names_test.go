package repotest

import (
	"strings"
	"testing"

	"github.com/fwilkerson/practices/capture"
	"github.com/fwilkerson/practices/claim"
)

// TestNamesEmbedded names a struct's embedded fields, each by its type's name. An embedded interface is no field.
func TestNamesEmbedded(t *testing.T) {
	root := t.TempDir()
	write(t, root, "server.go", "package shop\n\n"+
		"type Server struct {\n\t*Store\n\thttp.Handler\n\t*sync.Pool[a.B]\n}\n\n"+
		"type Store interface{ io.Closer }\n")
	write(t, root, "README.md", "`Server.Store`, `shop.Server.Handler` and `Server.Pool`, but no `Store.Closer`.\n")

	t.Chdir(root)
	got := failures(func(t testing.TB) { Names(t, "README.md") })
	want := []string{"README.md:1: `Store.Closer` names nothing in this repository. Fix it, or write it in words."}
	if diff := claim.Diff(want, got); diff != "" {
		t.Errorf("Names' problems differ (-want +got):\n%s", diff)
	}
}

// TestNamesFenced holds that Names takes a raw string in a Go code block for code, and not for a code span.
func TestNamesFenced(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, ".", "README.md", "```go\nconst greeting = `Hello`\n```\n")
	if got := failures(func(t testing.TB) { Names(t, "README.md") }); len(got) > 0 {
		t.Errorf("Names reported %q, want nothing", got)
	}
}

// TestNamesSkipsDirs plants a type in each directory that go test ./... skips, and a file there that is not Go.
func TestNamesSkipsDirs(t *testing.T) {
	root := t.TempDir()
	write(t, root, "README.md", "A `Vendored` and a `Draft`.\n")
	write(t, root, "vendor/x/x.go", "package x\n\ntype Vendored int\n")
	write(t, root, "_old/x.go", "package old\n\ntype Draft int\n")
	write(t, root, "_old/broken.go", "not Go, and never read")

	t.Chdir(root)
	got := failures(func(t testing.TB) { Names(t, "README.md") })
	want := []string{
		"README.md:1: `Vendored` names nothing in this repository. Fix it, or write it in words.",
		"README.md:1: `Draft` names nothing in this repository. Fix it, or write it in words.",
	}
	if diff := claim.Diff(want, got); diff != "" {
		t.Errorf("Names' problems differ (-want +got):\n%s", diff)
	}
}

// TestUnknownNames plants one doc in a scratch repository. Each of its code spans is one that Names allows, but for
// the two on its last lines.
func TestUnknownNames(t *testing.T) {
	root := t.TempDir()
	write(t, root, "order/order.go", "package order\n\ntype Order struct{ Total int }\n\nfunc (o *Order) Pay() {}\n")
	write(t, root, "order/order_test.go", "package order_test\n\nfunc TestPay() {}\n")
	write(t, root, "order/testdata/skipped.go", "not Go, and never read")
	write(t, root, "docs/order.md", `# Order

An `+"`Order`"+` holds its `+"`Order.Total`"+`, and `+"`order.Order.Pay`"+` pays it, as `+"`TestPay`"+` shows.
A lower-case word such as `+"`order`"+`, a file such as `+"`README.md`"+` and `+"`HTTP`"+` are no names.
So is `+"`http.Get`"+`, from a package outside the repository.
But `+"`Order.Refund`"+` names nothing.
Neither does `+"`order.Missing`"+`, though its package exists.
`)

	t.Chdir(root)
	got := failures(func(t testing.TB) { Names(t, "docs/*.md") })

	want := []string{
		"docs/order.md:6: `Order.Refund` names nothing in this repository. Fix it, or write it in words.",
		"docs/order.md:7: `order.Missing` names nothing in this repository. Fix it, or write it in words.",
	}
	if diff := claim.Diff(want, got); diff != "" {
		t.Errorf("Names' problems differ (-want +got):\n%s", diff)
	}

	capture.Text(t, "a doc that names two things the code does not declare", strings.Join(got, "\n"))
}

// TestUnknownNamesNoDoc holds that a pattern that matches no file fails, so a misspelled path never passes.
func TestUnknownNamesNoDoc(t *testing.T) {
	t.Chdir(t.TempDir())
	got := failures(func(t testing.TB) { Names(t, "README.md") })
	if len(got) != 1 {
		t.Fatalf("Names reported %q, want one problem for a doc that does not exist", got)
	}

	capture.Text(t, "a doc that does not exist", got[0])
}
