package style

import (
	"cmp"
	"fmt"
	"slices"
	"testing"

	"github.com/fwilkerson/practices/claim"
)

const sample = `package cart

import "errors"

const maxLines = 50 // constants and variables, in the order they were written

var errFull = errors.New("the cart is full")

// Cart holds lines.
type Cart struct{ lines []Line }

type Line struct{ price int }

type state int

const ( // the constants of a type stay under it
	open state = iota
	paid
)

// NewCart is a constructor.
func NewCart() *Cart { return &Cart{} }

// Add is a public method.
func (c *Cart) Add(l Line) error { return errFull }

func (c *Cart) Total() int {
	// A comment inside a body stays there.
	return len(c.lines)
}

// price is a private method.
func (c *Cart) price(l Line) int { return l.price } // It ignores c.

// Checkout is a public function.
func Checkout(c *Cart) error { return nil }

func Refund(c *Cart) error { return nil }

/*
parse is a private function.
*/
func parse(s string) (Line, error) { return Line{}, nil }

func round(n int) int { return n }
`

const shuffled = `package cart

import "errors"

func round(n int) int { return n }

/*
parse is a private function.
*/
func parse(s string) (Line, error) { return Line{}, nil }

// Checkout is a public function.
func Checkout(c *Cart) error { return nil }

const ( // the constants of a type stay under it
	open state = iota
	paid
)

const maxLines = 50 // constants and variables, in the order they were written

// price is a private method.
func (c *Cart) price(l Line) int { return l.price } // It ignores c.

func (c *Cart) Total() int {
	// A comment inside a body stays there.
	return len(c.lines)
}

type state int

type Line struct{ price int }

func Refund(c *Cart) error { return nil }

// Add is a public method.
func (c *Cart) Add(l Line) error { return errFull }

// Cart holds lines.
type Cart struct{ lines []Line }

var errFull = errors.New("the cart is full")

// NewCart is a constructor.
func NewCart() *Cart { return &Cart{} }
`

type orderCase struct {
	path     string // p.go if empty
	src      string
	want     string // src if empty
	problems []Problem
}

func TestCheckOrder(t *testing.T) {
	checkOrder(t, map[string]orderCase{
		"a file of each kind of declaration, with doc comments": {
			src:      shuffled,
			want:     sample,
			problems: fixed(10, "parse", "round"),
		},
		"names sort as plain strings": {
			src: `package p

func Update() {}

func URL() {}
`,
			want: `package p

func URL() {}

func Update() {}
`,
			problems: fixed(5, "URL", "Update"),
		},
		"a blank name is shown with its keyword": {
			src: `package p

func _() {}

var _ = 1
`,
			want: `package p

var _ = 1

func _() {}
`,
			problems: fixed(5, "var _", "func _"),
		},
		"init and main come right after the types of a main package": {
			src: `package main

func A() {}

func main() {}

func init() { A() }

type t int

func init() {}
`,
			want: `package main

type t int

func init() { A() }

func init() {}

func main() {}

func A() {}
`,
			problems: fixed(5, "main", "A"),
		},
		"init is a private function of any other package": {
			src: `package p

func A() {}

func a() {}

func init() { a() }

func init() {}

func z() {}
`,
		},
	})
}

func TestCheckOrderComments(t *testing.T) {
	checkOrder(t, map[string]orderCase{
		"a comment under the imports stays there": {
			path: "p_test.go",
			src: `package p

import "testing"

// These tests need no network.

func help() {}

func assert() {}

func (f fake) Get() {}

func TestB(t *testing.T) {}

// want is a sum.
var want = 1

func Testing() {}

func TestA(t *testing.T) {}

type fake struct{}
`,
			want: `package p

import "testing"

// These tests need no network.

// want is a sum.
var want = 1

type fake struct{}

func TestA(t *testing.T) {}

func TestB(t *testing.T) {}

func (f fake) Get() {}

func Testing() {}

func assert() {}

func help() {}
`,
			problems: fixed(9, "assert", "help"),
		},
		"a comment that touches the first declaration moves with it": {
			src: `package p

import "io" // For b.

// b reads.
func b(io.Reader) {}

func a() {}
`,
			want: `package p

import "io" // For b.

func a() {}

// b reads.
func b(io.Reader) {}
`,
			problems: fixed(8, "a", "b"),
		},
		"a comment that stands alone stops the fix": {
			src: `package p

func b() {}

// Helpers.

func a() {}
`,
			problems: []Problem{{5, standsAlone, false}},
		},
		"a comment after the last declaration stops the fix": {
			src: `package p

func b() {}

func a() {}

// More to come.
`,
			problems: []Problem{{7, standsAlone, false}},
		},
		"a comment may stand alone in a file that is in order": {
			src: `package p

func a() {}

// Helpers.

func b() {}
`,
		},
		"a line directive moves no problem": {
			src: `package p

//line x.go:900

func b() {}

func a() {}
`,
			want: `package p

//line x.go:900

func a() {}

func b() {}
`,
			problems: fixed(7, "a", "b"),
		},
	})
}

func TestCheckOrderOfTypes(t *testing.T) {
	checkOrder(t, map[string]orderCase{
		"a block of types sorts by its first name, and its types' constants follow it": {
			src: `package p

type b int

type (
	a int
	c int
)

const one c = 1

const two = c(2)
`,
			want: `package p

const two = c(2)

type (
	a int
	c int
)

const one c = 1

type b int
`,
			problems: fixed(5, "a", "b"),
		},
		"methods group by type, even a type of another file": {
			src: `package p

func (z Z) A() {}

func (m *M[K, V]) b() {}

func (m *M[K, V]) C() {}
`,
			want: `package p

func (m *M[K, V]) C() {}

func (m *M[K, V]) b() {}

func (z Z) A() {}
`,
			problems: fixed(5, "M.b", "Z.A"),
		},
		"a constructor returns a type of the file": {
			src: `package p

import "io"

type T[K any] struct{}

func NewT[K any]() (*T[K], error) { return nil, nil }

func (t T[K]) A() {}

func Add() {}

func NewOther() Other { return Other{} }

func NewReader() io.Reader { return nil }
`,
		},
	})
}

func TestCheckOrderSpacing(t *testing.T) {
	checkOrder(t, map[string]orderCase{
		"functions with no blank line between them keep none": {
			src: `package p

func b() {}
func a() {}

var _ = 1

func _() {}
`,
			want: `package p

var _ = 1

func _() {}

func a() {}
func b() {}
`,
			problems: fixed(4, "a", "b"),
		},
		"functions line up only with their new neighbors": {
			src: `package p

func long() {} // one
func b()    {} // two

func c() {}
`,
			want: `package p

func b() {} // two

func c() {}

func long() {} // one
`,
			problems: fixed(4, "b", "long"),
		},
	})
}

func checkOrder(t *testing.T, cases map[string]orderCase) {
	for rule, tc := range cases {
		t.Run(rule, func(t *testing.T) {
			path, want := cmp.Or(tc.path, "p.go"), cmp.Or(tc.want, tc.src)
			got, problems, err := Check(path, []byte(tc.src))
			claim.Must(t, err)
			if diff := claim.Diff(want, string(got)); diff != "" {
				t.Errorf("Check returned another file (-want +got):\n%s", diff)
			}

			if !slices.Equal(problems, tc.problems) {
				t.Errorf("Check found %+v; want %+v", problems, tc.problems)
			}

			again, _, err := Check(path, got)
			claim.Must(t, err)
			if diff := claim.Diff(string(got), string(again)); diff != "" {
				t.Errorf("a second Check changed the file (-first +second):\n%s", diff)
			}
		})
	}
}

func fixed(line int, name, below string) []Problem {
	return []Problem{{Line: line, Msg: fmt.Sprintf(outOfOrder, name, below), Fixed: true}}
}
