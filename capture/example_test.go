package capture_test

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"testing"

	"github.com/fwilkerson/practices/capture"
)

// checkout stands for the test named TestCheckout, which go test would pass to the test's func.
type checkout struct {
	testing.TB
	cleanups []func()
}

func (*checkout) Name() string       { return "TestCheckout" }
func (*checkout) Helper()            {}
func (*checkout) Failed() bool       { return false }
func (c *checkout) Cleanup(f func()) { c.cleanups = append(c.cleanups, f) }

// end runs c's cleanups, as go test does when the test ends.
func (c *checkout) end() {
	for _, f := range c.cleanups {
		f()
	}
}

// Example writes the capture of a test that shows a cart, then a refund that the program refused. It prints the
// capture, then deletes it, since no test of this package is named TestCheckout.
func Example() {
	t := &checkout{}
	capture.Page(t, "an empty cart", `<!doctype html><html><head><title>Cart</title><style>h1{}</style></head>
<body><h1>Your cart</h1><p>Your cart is <em>empty</em>.</p><a href="/">Find a restaurant</a>
<script>track()</script></body></html>`)
	capture.Text(t, "a refund of an order that does not exist", "$ shop refund 42\nshop: no order 42\n")
	t.end()

	path := filepath.Join("testdata", "shown", "TestCheckout.txtar")
	body, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Print(string(body))
	for _, gone := range []string{path, filepath.Dir(path), filepath.Dir(filepath.Dir(path))} {
		_ = os.Remove(gone) // A directory that holds another capture stays.
	}
	// Output:
	// TestCheckout shows each state below. go test writes this file again on each run.
	// -- an empty cart --
	// Cart
	// Your cart
	// Your cart is empty.
	// Find a restaurant
	// -- a refund of an order that does not exist --
	// $ shop refund 42
	// shop: no order 42
}
