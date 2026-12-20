package capture

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fwilkerson/practices/claim"
)

func TestVisible(t *testing.T) {
	for name, tc := range map[string]struct{ page, want string }{
		"a block starts a line":     {"<h1>Cart</h1><p>Your cart is <b>empty</b>.</p>", "Cart\nYour cart is empty.\n"},
		"a run of space is one":     {"<p>Pay\n\t  now</p>", "Pay now\n"},
		"a character reference":     {"<p>Fish &amp; chips &lt;3</p>", "Fish & chips <3\n"},
		"no script, style or note":  {"<style>p{}</style><script>a<b</script><!-- x --><p>Hi</p>", "Hi\n"},
		"no template":               {"<template><p>Later</p></template><p>Now</p>", "Now\n"},
		"no hidden element":         {"<div hidden><div>a</div>b</div><div>c</div>", "c\n"},
		"no hidden input":           {"<form><input type=hidden value=x><input type='submit' value='Pay'></form>", "Pay\n"},
		"a placeholder":             {"<label>Name <input placeholder=\"Ada\"></label>", "Name Ada\n"},
		"a pre keeps its lines":     {"<pre>a  b\nc</pre><p>d</p>", "a  b\nc\nd\n"},
		"a table's cells in order":  {"<table><tr><th>Item</th><td>$9</td></tr></table>", "Item\n$9\n"},
		"a br ends a line":          {"<p>1 Main St<br>Austin</p>", "1 Main St\nAustin\n"},
		"a title is a line":         {"<html><head><title>Cart</title></head><body><main>Hi</main></body></html>", "Cart\nHi\n"},
		"a less-than sign as text":  {"<p>1 < 2</p>", "1 < 2\n"},
		"a tag over two lines":      {"<a\nhref=\"/\">Home</a>", "Home\n"},
		"a self-closed hidden span": {"<p>a<span hidden/>b</p>", "ab\n"},
	} {
		if got := visible(tc.page); got != tc.want {
			t.Errorf("%s: visible(%q) = %q, want %q", name, tc.page, got, tc.want)
		}
	}
}

// TestTextEachRun holds that a capture holds the states of the test's last run, in order, and of no earlier run.
func TestTextEachRun(t *testing.T) {
	was := dir
	dir = t.TempDir()
	t.Cleanup(func() { dir = was })
	earlier := &named{TB: t, name: "TestShop"}
	Text(earlier, "a state of an earlier run", "Hi")
	earlier.end()
	run := &named{TB: t, name: "TestShop"}
	Text(run, "an empty cart", "Your cart is empty.")
	Text(run, "a full cart", "1 item\n")
	run.end()

	got, err := os.ReadFile(filepath.Join(dir, "testdata", "shown", "TestShop.txtar"))
	claim.Must(t, err)
	want := "TestShop shows each state below. go test writes this file again on each run.\n" +
		"-- an empty cart --\nYour cart is empty.\n-- a full cart --\n1 item\n"
	if string(got) != want {
		t.Errorf("the capture holds %q, want %q", got, want)
	}
}

// TestTextKeepsAnUnchangedCapture holds that a run which shows what the capture holds leaves the file and its
// directory untouched. go test keeps a package's result by the times of the files its tests read. A capture written
// again on each run would lose that result.
func TestTextKeepsAnUnchangedCapture(t *testing.T) {
	was := dir
	dir = t.TempDir()
	t.Cleanup(func() { dir = was })
	show := func() (file, shown os.FileInfo) {
		run := &named{TB: t, name: "TestShop"}
		Text(run, "an empty cart", "Your cart is empty.")
		run.end()
		file, err := os.Stat(filepath.Join(dir, "testdata", "shown", "TestShop.txtar"))
		claim.Must(t, err)
		shown, err = os.Stat(filepath.Join(dir, "testdata", "shown"))
		claim.Must(t, err)
		return file, shown
	}

	file, shown := show()
	fileAgain, shownAgain := show()
	if !os.SameFile(file, fileAgain) || !file.ModTime().Equal(fileAgain.ModTime()) {
		t.Errorf("the second run wrote the capture again, though it showed the same states")
	}

	if !shown.ModTime().Equal(shownAgain.ModTime()) {
		t.Errorf("the second run moved the time of testdata/shown from %v to %v", shown.ModTime(), shownAgain.ModTime())
	}
}

// named is a test of the name it holds, such as a run of an earlier go test. It runs its cleanups when it ends.
type named struct {
	testing.TB
	name     string
	cleanups []func()
}

func (n *named) Name() string     { return n.name }
func (n *named) Cleanup(f func()) { n.cleanups = append(n.cleanups, f) }

// end runs n's cleanups, as go test does when a test ends.
func (n *named) end() {
	for _, f := range n.cleanups {
		f()
	}
}
