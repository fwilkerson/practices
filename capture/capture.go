// Package capture writes what a program showed its user in a test, so the prose agent can judge it as that user. A
// test passes each state it reached to Text or Page:
//
//	func TestCheckout(t *testing.T) {
//		_, page := diner.Get(t, "/cart")
//		capture.Page(t, "an empty cart", page)
//
//		out, _ := exec.Command("shop", "refund", "42").CombinedOutput()
//		capture.Text(t, "a refund of an order that does not exist", "$ shop refund 42\n"+string(out))
//	}
//
// Each test writes one file, its capture, under testdata/shown in its package's directory. The capture above is
// testdata/shown/TestCheckout.txtar:
//
//	TestCheckout shows each state below. go test writes this file again on each run.
//	-- an empty cart --
//	Your cart
//	Your cart is empty.
//	Find a restaurant
//	-- a refund of an order that does not exist --
//	$ shop refund 42
//	shop: no order 42. Run shop orders to list them.
//
// A capture holds the states in the order the test showed them. Each run of the test that passes writes the whole file
// again, unless the file holds those states already. So the file holds the states of the last run that passed. A run
// that shows nothing new leaves the file's time as it was. So go test's cache keeps the result of each package that
// read the file. A test that fails writes nothing. A subtest writes a
// file of its own, in a directory named for its parent. In a file's name, an underscore stands for each character of
// the test's name that go get refuses, such as a quote. A dash starts a part of the name that is empty, or that starts
// with a dot or an underscore. Check each capture in. Then a review shows how the text a user sees changed, and
// repotest.Shown reads in CI what it reads on your machine. A test replaces a value that changes on each run, such as
// an id or a time, before it passes the text.
//
// Page turns HTML into the text a user sees, in the order of the source. Each block, such as a heading, a paragraph
// or a list item, is a line. It leaves out tags, scripts, styles, templates and comments. It leaves out an element
// with the hidden attribute too, and an input of type hidden. It keeps the value of an input that is a button, and an
// input's placeholder. It reads no style sheet, so CSS that hides or moves an element changes nothing.
//
// A capture whose test is gone stays until someone deletes it, and repotest.Shown fails on it. Command prose lists
// each line of a capture's states as a piece whose reader is the program's user.
package capture

import (
	"bytes"
	"cmp"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/fwilkerson/practices/internal/prose"
)

// dir is the directory of the test's package, where go test starts the test. A test that changes its working
// directory still writes its capture there.
var dir, _ = os.Getwd()

// shown holds the states that each test has shown, in order, by the test.
var shown struct {
	sync.Mutex
	states map[testing.TB][]prose.State
}

// Text adds a state to t's capture: text, what a command printed, as its user saw it. state names what the user did
// or saw happen, such as "a refund of an order that does not exist". Each non-breaking space of text becomes a space,
// so a capture of go-cmp's output reads the same on each run. When t ends, Text writes the capture, unless t failed.
// It fails t when it cannot write it.
func Text(t testing.TB, state, text string) {
	t.Helper()
	shown.Lock()
	defer shown.Unlock()
	if shown.states == nil {
		shown.states = map[testing.TB][]prose.State{}
	}

	if _, ok := shown.states[t]; !ok {
		t.Cleanup(func() { write(t) })
	}

	text = strings.ReplaceAll(text, "\xc2\xa0", " ")
	shown.states[t] = append(shown.states[t], prose.State{Name: state, Text: text})
}

// write writes t's capture, which holds each state that t showed, unless t failed. It fails t when it cannot.
func write(t testing.TB) {
	shown.Lock()
	states := shown.states[t]
	delete(shown.states, t)
	shown.Unlock()

	if t.Failed() {
		return
	}

	if err := writeFile(filepath.Join(dir, prose.CaptureFile(t.Name())), prose.Capture(t.Name(), states)); err != nil {
		t.Error(err)
	}
}

// Page adds a state to t's capture, as Text does: the text a user sees on page, which is HTML. state names what the
// user did or saw happen, such as "an empty cart".
func Page(t testing.TB, state, page string) {
	t.Helper()
	Text(t, state, visible(page))
}

// writeFile writes body to the file at path, unless the file holds body already, and makes the directories above it.
// It renames a new file into place, so a test of another package that reads the file never reads half of it.
func writeFile(path string, body []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, body) {
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".capture-*")
	if err != nil {
		return err
	}

	_, err = tmp.Write(body)
	if err := cmp.Or(err, tmp.Close()); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}

	return os.Rename(tmp.Name(), path)
}
