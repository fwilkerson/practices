package repotest

import (
	"strings"
	"testing"

	"github.com/fwilkerson/practices/capture"
	"github.com/fwilkerson/practices/claim"
)

// TestUnlisted plants a module whose packages import each kind of path, and reads which imports no row lists. Each
// outside module is a directory of the scratch repository, so go list fetches nothing.
func TestUnlisted(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", `module example.com/shop

go 1.27

require (
	example.com/log v0.0.0
	example.com/logger v0.0.0
	nodot v0.0.0
	github.com/fwilkerson/practices v0.0.0
)

replace (
	example.com/log => ./mods/log
	example.com/logger => ./mods/logger
	nodot => ./mods/nodot
	github.com/fwilkerson/practices => ./mods/practices
)
`)
	for dir, module := range map[string]string{"log": "example.com/log", "logger": "example.com/logger",
		"nodot": "nodot", "practices": "github.com/fwilkerson/practices"} {
		write(t, root, "mods/"+dir+"/go.mod", "module "+module+"\n\ngo 1.27\n")
		write(t, root, "mods/"+dir+"/sub/sub.go", "package sub\n")
	}

	write(t, root, "shop.go", "package shop\n\nimport (\n\t_ \"fmt\"\n\t_ \"example.com/shop/cart\"\n"+
		"\t_ \"example.com/logger/sub\"\n\t_ \"nodot/sub\"\n)\n")
	write(t, root, "cart/cart.go", "package cart\n\nimport (\n\t_ \"example.com/log/sub\"\n"+
		"\t_ \"example.com/logger/sub\"\n\t_ \"github.com/fwilkerson/practices/sub\"\n)\n")
	write(t, root, "cart/cart_test.go", "package cart\n\nimport (\n\t_ \"example.com/logger/sub\"\n"+
		"\t_ \"github.com/fwilkerson/practices/sub\"\n)\n")
	write(t, root, "till/till_test.go", "package till\n\nimport (\n\t_ \"example.com/log/sub\"\n"+
		"\t_ \"github.com/fwilkerson/practices/sub\"\n)\n")

	t.Chdir(root)
	got := failures(func(t testing.TB) {
		Outside(t, map[string][]string{".": {"example.com/logger"}, "cart": {"example.com/log"}})
	})

	const fix = ": use the standard library, or list the module for "
	const end = " in outside, with the reason in a comment above it."
	want := []string{
		"example.com/shop imports nodot/sub" + fix + `"."` + end,
		"example.com/shop/cart imports example.com/logger/sub" + fix + `"cart"` + end,
		"example.com/shop/cart imports github.com/fwilkerson/practices/sub" + fix + `"cart"` + end,
		"example.com/shop/till imports example.com/log/sub" + fix + `"till"` + end,
	}
	if diff := claim.Diff(want, got); diff != "" {
		t.Errorf("Outside's problems differ (-want +got):\n%s", diff)
	}

	capture.Text(t, "four imports of modules that no row lists", strings.Join(got, "\n"))
}

// TestUnlistedPackage lists one package of a module, whose other packages then have no row.
func TestUnlistedPackage(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/shop\n\ngo 1.27\n\nrequire example.com/log v0.0.0\n\n"+
		"replace example.com/log => ./mods/log\n")
	write(t, root, "mods/log/go.mod", "module example.com/log\n\ngo 1.27\n")
	for _, pkg := range []string{"text", "text/color", "textual"} {
		write(t, root, "mods/log/"+pkg+"/a.go", "package a\n")
	}

	write(t, root, "shop.go", "package shop\n\nimport (\n\t_ \"example.com/log/text\"\n"+
		"\t_ \"example.com/log/text/color\"\n\t_ \"example.com/log/textual\"\n)\n")

	t.Chdir(root)
	got := strings.Join(failures(func(t testing.TB) {
		Outside(t, map[string][]string{".": {"example.com/log/text"}})
	}), "\n")
	if !claim.Holds(strings.Count(got, " imports ") == 1, strings.Contains(got, "imports example.com/log/textual:")) {
		t.Errorf("Outside reported %q, want example.com/log/textual alone", got)
	}
}

// TestUnlistedPrefix imports two modules that no row lists. The path of one starts with a listed module's path, and
// the path of the other with the main module's.
func TestUnlistedPrefix(t *testing.T) {
	root := t.TempDir()
	mod := "module example.com/shop\n\ngo 1.27\n"
	for dir, module := range map[string]string{"log": "example.com/log", "log2": "example.com/log/v2",
		"shoplog": "example.com/shop/log"} {
		version := "v0.0.0"
		if dir == "log2" {
			version = "v2.0.0"
		}

		mod += "\nrequire " + module + " " + version + "\n\nreplace " + module + " => ./mods/" + dir + "\n"
		write(t, root, "mods/"+dir+"/go.mod", "module "+module+"\n\ngo 1.27\n")
		write(t, root, "mods/"+dir+"/log.go", "package log\n")
	}

	write(t, root, "go.mod", mod)
	write(t, root, "shop.go", "package shop\n\nimport (\n\t_ \"example.com/log\"\n"+
		"\t_ \"example.com/log/v2\"\n\t_ \"example.com/shop/log\"\n)\n")

	t.Chdir(root)
	got := strings.Join(failures(func(t testing.TB) {
		Outside(t, map[string][]string{".": {"example.com/log"}})
	}), "\n")
	if !claim.Holds(strings.Count(got, " imports ") == 2, strings.Contains(got, "imports example.com/log/v2:"),
		strings.Contains(got, "imports example.com/shop/log:")) {
		t.Errorf("Outside reported %q, want example.com/log/v2 and example.com/shop/log", got)
	}
}
