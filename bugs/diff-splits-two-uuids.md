# claim.Diff splits two UUIDs into pieces

Found 2026-12-22, by the rework of package `claim`.

## What happens

A test passes two `uuid.UUID` values straight to `claim.Diff`, or two pointers to them. Where the two share most of
their text, the diff prints the shared text once, then the endings alone:

```text
  uuid.UUID(Inverse(String, strings.Join({
  	"019b4a60-0000-7000-8000-00000000000",
- 	"a",
+ 	"b",
  }, "")))
```

So neither UUID appears whole, and the developer joins the pieces by hand. In `claim/claim.go`, `Diff` gives go-cmp a
Transformer that turns a UUID into a string, and go-cmp splits two long strings where they differ. A UUID in a struct
field, a slice, a map or an `any` already prints whole.

## What should happen

The doc of `Diff` says that a UUID appears as text. So the diff of two UUIDs holds the whole text of each, for:

- two bare UUIDs, and two pointers to UUIDs
- two UUIDs in an `any`, such as a value of a `map[string]any`, which prints them whole today

Two long strings that are no UUIDs still print as they do now, split where they differ.

## How to see it

Call `claim.Diff` on `uuid.MustParse("019b4a60-0000-7000-8000-00000000000a")` and the same UUID that ends in `b`. The
result contains neither string.

Two fixes were tried. A Comparer on `uuid.UUID` in place of the Transformer prints a UUID in an `any` as 16 bytes. A
Transformer to a private string type, with a Comparer on that type, printed each case above whole.
