# go tool style counts each word of a code span that wraps onto the next line

Found 2026-12-22, by the rework of package `cmd/style`.

## What happens

A user wraps a paragraph of a Markdown file inside a code span, so the span opens on one line and closes on the next.
`go tool style -l doc.md` then goes wrong in two ways. I ran both:

- It counts each word of the span, and reports a sentence that is short enough.
- It pairs the backtick that closes the span with the one that opens the next span on that line. The text between the
  two counts as one word, so style misses a sentence that is too long.

In `internal/prose/markdown.go`, `markdownText` replaces code spans one line at a time, with the pattern `codeSpan`.
So it never sees a span that crosses a line end.

## What should happen

The package doc of `cmd/style` says that "a code span counts as one word", and that a sentence has at most 25 words. So:

- The first file below has a sentence of 23 words, and style reports nothing.
- The second file below has a sentence of 35 words, and style reports line 1.
- A backtick with no partner in its paragraph starts no span, so the words after it still count.
- A problem still names the line of the file on which its sentence starts.

## How to see it

The first file is reported today, and should not be:

```sh
words() { printf 'word %.0s' $(seq "$1"); }
printf '%sof `go tool\nstyle -l order` end.\n' "$(words 20)" > wrap.md
go tool style -l wrap.md
```

The second file is not reported today, and should be:

```sh
printf 'Run `go tool\nstyle` %sthen `go` now.\n' "$(words 30)" > hide.md
go tool style -l hide.md
```
