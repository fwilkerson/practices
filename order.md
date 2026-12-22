# Spec: go tool style puts a file's declarations in order

Status: Approved, 2026-12-21

## Overview

`go tool style` gives each Go file one order, so a reader knows where to look in any file. Files follow no one order
today. Take the files of 3 functions or more: only 26% of practices' files hold every constant, variable and type above
the functions. In odh it is 19%, and in kiln 31%.

The order is Uber's, but for the functions. Uber sorts those by call order, and Frank wants them by name. A reader finds
a public function near the top, and goes to a private one through the editor.

```go
package cart

const maxLines = 50 // constants and variables, in the order they were written

var errFull = errors.New("the cart is full")

type Cart struct{ ... } // types, by name

type state int

const ( // the constants of a type stay under it
	open state = iota
	paid
)

func NewCart() *Cart // each type's constructors, then its public methods, then its private ones

func (c *Cart) Add(l Line) error

func (c *Cart) Total() int

func (c *Cart) price(l Line) int

func Checkout(c *Cart) error // public functions, by name

func Refund(c *Cart) error

func parse(s string) (Line, error) // private functions, by name

func round(n int) int
```

In a `main` package, `init` and `main` come right after the types.

## Goals

- `go tool style` puts each file in this order, and `go tool style -l` lists each file that is not.
- The fix never changes what a program does.
- A comment stays with the code it is about.

## Non-goals

- Generated files, which style skips today.
- The order inside a `const`, `var` or `type` block, of a struct's fields, or of an interface's methods.
- Moving code from one file to another.

## Design

- **Names sort as `go doc` sorts them:** by plain string order, so `URL` comes before `Update`. Where one block declares
  several types, the first name counts.
- **Methods are grouped by type, and the groups sort by the type's name.** A group may belong to a type of another file.
- **A constructor** is a public function whose name starts with `New`. Its first result is a type of the same file, or a
  pointer to one.
- **A type's constants** are a `const` block whose first line names a type of the same file.
- **Variables and `init` functions keep the order they were written in.** Go sets variables and runs `init` functions
  in that order, so a new one could change what the program does.
- **The fix moves source text, with the doc comment above it.** It does not print the file again from its syntax tree,
  which can misplace a comment.
- **A comment right under the imports stays there,** when a blank line parts it from the first declaration. Most say
  what the file holds, as in 45 test files of odh.
- **Any other comment that stands alone between two declarations stops the fix.** style cannot tell what the comment is
  about, so it reports the file and leaves the order to the writer. Only one file of odh holds one today.
- **Test files take the same order.** The tests come first, by name, and their helpers after them. `go test` runs tests
  in the order of the file, so a test that relies on an earlier one can then fail. Such a test is a bug to fix.
- **Each file has at most one problem of order,** at the first declaration that is out of place:

  ```text
  cart/cart.go:40: Checkout is out of order: it goes above parse. Run go tool style to fix the order.
  ```


## Rollout

Nearly every file changes once. Each repository takes that in one commit that holds nothing else, listed in
`.git-blame-ignore-revs`, so `git blame` can skip it.

## Acceptance tests

### 1. A file is put in order

- **Given**: a file that holds the declarations of the sample above, in another order.
- **When**: someone runs `go tool style`.
- **Then**: the file matches the sample. Each doc comment sits above the declaration it was on.

### 2. A list changes nothing

- **Given**: the same file.
- **When**: someone runs `go tool style -l`.
- **Then**: it prints one problem of order for the file, at the first declaration out of place, and exits 1. The file
  is unchanged.

### 3. A second run changes nothing

- **Given**: a file that `go tool style` put in order.
- **When**: someone runs `go tool style` again.
- **Then**: the file is unchanged.

### 4. Variables and init functions keep their order

- **Given**: a file with two variables whose values depend on which is set first, and two `init` functions, all below
  other functions.
- **When**: someone runs `go tool style`, and then the program.
- **Then**: the program prints what it printed before.

### 5. A comment that stands alone stops the fix

- **Given**: a file out of order, with a comment that stands alone between two functions.
- **When**: someone runs `go tool style`.
- **Then**: the order is unchanged. style names the line of the comment, says to join the comment to a declaration or
  delete it, and exits 1.

### 6. A test file is put in order, under its first comment

- **Given**: a `_test.go` file with a comment that stands alone under the imports, and helpers above the tests.
- **When**: someone runs `go tool style`.
- **Then**: the comment is still under the imports. The types and variables follow it, then the tests by name, then the
  helpers by name.

### 7. Real code still works

- **Given**: a copy of practices, of odh and of kiln.
- **When**: someone runs `go tool style` on each.
- **Then**: `go vet ./...` passes in each, and each file holds the same declarations as before. The tests of practices
  pass.
