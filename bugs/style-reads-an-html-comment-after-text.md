# go tool style counts the words of an HTML comment that follows text on its line

Found 2026-12-22, by the rework of package `cmd/style`.

## What happens

A user puts an HTML comment after text in a Markdown file, such as `<!-- rumdl-disable-line MD013 -->` at the end of a
line. `go tool style -l doc.md` adds the comment's words to the sentence around it, or to the next one. So it reports a
sentence that is short enough. I ran the command below.

In `internal/prose/markdown.go`, `kind` finds a comment only where a line starts with `<!--`.

## What should happen

The package doc of `cmd/style` says that an HTML comment is not read. So:

- The file below has a sentence of 2 words and one of 23, and style reports nothing.
- A comment that starts after text and ends on a later line adds no words either.
- The text before the comment, on the same line, still counts.
- A `<!--` inside a code span or a code block starts no comment.

## How to see it

```sh
printf 'A row. <!-- rumdl-disable-line MD013 -->\n%send.\n' "$(printf 'word %.0s' $(seq 22))" > note.md
go tool style -l note.md
```

It prints `note.md:1: a sentence that starts here has more than 25 words.` and so on.
