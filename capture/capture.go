// Package capture saves the text a program showed its user in a test, so a reviewer can read it as that user would.
// The test names each state it reached:
//
//	func TestCheckout(t *testing.T) {
//		_, page := diner.Get(t, "/cart")
//		capture.Page(t, "an empty cart", page)
//
//		out, _ := exec.Command("shop", "refund", "42").CombinedOutput()
//		capture.Text(t, "a refund of an order that does not exist", "$ shop refund 42\n"+string(out))
//	}
//
// If the test passes, its states replace the ones in its capture, the file testdata/shown/TestCheckout.txtar:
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
// Check the capture in, and each diff shows how the text changed. Replace an id, a time or anything else that varies
// between runs before you pass the text.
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

// dir is read at startup, since a test may change its working directory.
var dir, _ = os.Getwd()

var shown struct {
	sync.Mutex
	states map[testing.TB][]prose.State
}

// Text adds what a command printed to t's capture. state says what the user did or saw, such as "an empty cart".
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

	// go-cmp swaps in non-breaking spaces at random, which would change the capture on each run.
	text = strings.ReplaceAll(text, "\xc2\xa0", " ")
	shown.states[t] = append(shown.states[t], prose.State{Name: state, Text: text})
}

func write(t testing.TB) {
	shown.Lock()
	states := shown.states[t]
	delete(shown.states, t)
	shown.Unlock()

	// A failed test may have stopped before it showed every state.
	if t.Failed() {
		return
	}

	if err := writeFile(filepath.Join(dir, prose.CaptureFile(t.Name())), prose.Capture(t.Name(), states)); err != nil {
		t.Error(err)
	}
}

// Page adds the text a user sees on an HTML page to t's capture. It reads no CSS, so it keeps text that only a style
// sheet hides.
func Page(t testing.TB, state, page string) {
	t.Helper()
	Text(t, state, visible(page))
}

func writeFile(path string, body []byte) error {
	// A new modification time would make go test rerun each package whose tests read the file.
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, body) {
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	// Rename a finished file into place, so a test of another package never reads half of one.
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
