# Spec 1: size counts JavaScript, TypeScript, HTML, CSS, SQL and templ

Status: Approved, 2026-12-23

## Overview

`go tool size` counts only Go today, so a project's front end and its SQL files show as nothing. After this spec,
the same table counts the lines of JavaScript, TypeScript, HTML, CSS, SQL and templ files too. A new flag,
`-languages`, splits the code column by language, so a developer sees which directory holds how much of each:

```text
$ go tool size .
        code   fake   test  bench  generated  comment  test%  comment%
docs       0      0      0      0          0        0      -         -
order     15      0     13      0          0        3    86%       10%
web      120      0     30      0          1       12    25%        8%
*          0      0     12      0          0        1      -        8%
.        135      0     55      0          1       16    40%        8%

$ go tool size -languages .
          go     js     ts   html    css    sql  templ
docs       0      0      0      0      0      0      0
order     15      0      0      0      0      0      0
web        0     40      0      0     30      0     50
*          0      0      0      0      0      0      0
.         15     40      0      0     30      0     50
```

The numbers above only show the form. What showed the need: the developer's projects hold front ends and SQL that
size reports as 0 lines.

- nxtpcs-clean, which the developer named as the example, renders its HTML on the server from 53 `.templ` files of
  9,138 lines. It also holds 112 `.sql` files of 4,285 lines, and 35 `.ts` files of browser tests.
- nxtpcs.com holds 97 `.sql` and 40 `.templ` files.
- odh holds 12 `.js`, 7 `.css` and 7 `.html` files, and eidos 38 `.html` files.

## Goals

- A line of a JavaScript, TypeScript, HTML, CSS, SQL or templ file counts in the same columns as a line of Go. It is
  code, test, generated or comment, by the rules the Technical Plan gives for each language.
- `go tool size -languages` prints the code column alone, with a column for each language. Each row adds up to its
  number in the code column.
- A line inside a `<script>` or a `<style>` element of an HTML file counts as JavaScript or as CSS.
- A file whose name says it is minified, such as `htmx.min.js`, counts as generated, and never as code.
- A file of the six new languages under a directory named `test`, `tests` or `e2e` counts as test, as does one
  named like `cart.spec.ts`.
- A Go template's comment, `{{/* */}}`, in an HTML file counts as comment.
- size skips each file and directory that git ignores, of every language and of Go. It also skips each directory
  named `node_modules`.
- `go tool size -comments` still adds up to the comment column. One new column holds the comment lines of the six
  new languages.
- Nothing that a file of the six new languages holds stops the command. Only what a Go file holds can, as today.

## Non-goals

- Other file types, such as `.scss`, `.svelte`, `.vue` and `.tmpl`. The developer's projects hold one `.tmpl`
  file, in onepage. A project that holds such files would show the need.
- JSX. The developer put it out of scope on 2026-12-23: their projects render HTML on the server, and gavel's JSX was
  an experiment. A `.jsx` or `.tsx` file still counts, by the rules of JavaScript and TypeScript, which know no
  JSX. So a JSX comment, `{/* */}`, counts as code.
- A `<script>` or a `<style>` element inside a `.templ` file. Its lines count as templ. nxtpcs-clean's `.templ`
  files hold 10 lines that open a `<script>`, in 9,138.
- SQL inside a Go string. It counts as Go code, as today. odh writes its SQL in Go strings.
- A bench or a fake column for the new languages. A project with files such as `cart.bench.ts` would show the need.
- A split of the comment lines of the new languages by what each documents, as `-comments` splits Go's.
- Recognizing a regular expression in JavaScript. The Technical Plan states what miscounts without it. A file in a
  project that holds such a line would show the need.
- Counting a directory whose name starts with `_`, such as Jest's `__tests__`. `style.Skips` skips it, as today.

## Open Questions

## Acceptance tests

### 1. The table counts a file of each language

- **Given**: a directory that holds a Go file, and a JavaScript, a TypeScript, an HTML, a CSS and a SQL file. Each
  holds lines of code and lines that are only a comment.
- **When**: someone runs `go tool size` on the directory.
- **Then**: the directory's code column is the code lines of all six files, and its comment column is their comment
  lines.

### 2. -languages splits the code column by language

- **Given**: the directory of test 1, inside a parent directory.
- **When**: someone runs `go tool size -languages` on the parent.
- **Then**: the table has a column for Go and for each of the five languages of test 1. The directory's row holds each
  file's code lines under its language, and the row adds up to the code column of `go tool size` on the same parent.

### 3. A comment marker inside a string is code, and a blank line counts only inside a comment or a string

- **Given**: a JavaScript, a CSS and a SQL file. Each holds a string with the language's comment marker inside, a
  block comment over several lines with a blank line inside, a comment after code on one line, and a blank line
  between two lines of code.
- **When**: someone runs `go tool size` on their directory.
- **Then**: each line with the string, and the line with code before a comment, counts as code. Each line of the
  block comment counts as comment, the blank one too. The blank line between code counts as nothing.

### 4. A test file of another language counts as test

- **Given**: a directory that holds `cart.ts`, `cart.test.ts` and `cart.spec.js`.
- **When**: someone runs `go tool size` on it.
- **Then**: the code column counts only the code lines of `cart.ts`, and the test column counts those of the other
  two files.

### 5. A minified file counts as generated

- **Given**: a directory that holds `site.js`, `lib.min.js` and `lib.min.css`. Each minified file holds a comment
  line too.
- **When**: someone runs `go tool size` on it.
- **Then**: the generated column counts every line of the two minified files that is not blank. The code and
  comment columns count only `site.js`.

### 6. size skips node_modules

- **Given**: a directory that holds `app.js`, and `node_modules/lib/index.js`.
- **When**: someone runs `go tool size` on it.
- **Then**: the table counts the lines of `app.js`, and none of `index.js`. It prints no row for `node_modules`.

### 7. A script or a style element in an HTML file counts as JavaScript or CSS

- **Given**: a directory that holds one HTML file. It has markup, a `<style>` element and a `<script>` element,
  each over several lines, with a comment line of its language inside each element, and an HTML comment outside
  them.
- **When**: someone runs `go tool size -languages` on it, and `go tool size` on it.
- **Then**: the css column counts the code lines inside the `<style>` element, the js column those inside the
  `<script>` element, and the html column the rest. The comment column counts all three comment lines.

### 8. -comments adds up with the other languages

- **Given**: a directory that holds a Go file with a package doc, and a TypeScript file with comment lines.
- **When**: someone runs `go tool size -comments` on it, and `go tool size` on it.
- **Then**: the TypeScript file's comment lines stand in a column of their own. The row of `-comments` adds up to
  the comment column of `go tool size`.

### 9. The row of a directory's own files counts every language

- **Given**: a directory that holds `main.go` and `app.ts` themselves, and one subdirectory.
- **When**: someone runs `go tool size` on it.
- **Then**: one row counts the code lines of both files, and the row's name does not end in `.go`.

### 10. An unclosed comment in a CSS file does not stop the command

- **Given**: a directory that holds a Go file, and a CSS file whose last comment never closes.
- **When**: someone runs `go tool size` on it.
- **Then**: the command succeeds and prints the table. Each line from the comment's start to the file's end counts as
  comment.

### 11. A file under a directory named tests or e2e counts as test

- **Given**: a git repository that holds `app.ts`, `tests/browser/helper.ts` and `e2e/helpers/seed.ts`.
- **When**: someone runs `go tool size` on it, and on its `tests/browser` directory.
- **Then**: in the first table, the test column counts the code lines of `helper.ts` and `seed.ts`, and the code
  column counts only `app.ts`. In the second, the test column counts the code lines of `helper.ts`.

### 12. A Go template's comment in an HTML file counts as comment

- **Given**: a directory that holds one HTML file, with markup and a `{{/* */}}` comment over several lines.
- **When**: someone runs `go tool size` on it.
- **Then**: the comment column counts each line of the template's comment, and the code column counts the markup.

### 13. size skips what git ignores

- **Given**: a git repository whose `.gitignore` names `build/`. It holds `app.js`, `main.go`, and
  `build/out.js` and `build/out.go`.
- **When**: someone runs `go tool size` on it.
- **Then**: the table counts the lines of `app.js` and `main.go`, and none of the two files under `build`. It
  prints no row for `build`.

### 14. A templ file counts in the table

- **Given**: a directory that holds one `.templ` file, with lines of code and lines that are only a `//` comment.
- **When**: someone runs `go tool size` on it, and `go tool size -languages` on it.
- **Then**: the code column counts the file's code lines, and the comment column its comment lines. The templ column
  of `-languages` holds the same code lines.

## Technical Plan

All of it is in `cmd/size`, which reads its files by itself. `internal/style` does not change.

### Which file is which language

By the file's extension:

| Language   | Column  | Extensions                    |
|------------|---------|-------------------------------|
| Go         | `go`    | `.go`                         |
| JavaScript | `js`    | `.js`, `.mjs`, `.cjs`, `.jsx` |
| TypeScript | `ts`    | `.ts`, `.mts`, `.cts`, `.tsx` |
| HTML       | `html`  | `.html`, `.htm`               |
| CSS        | `css`   | `.css`                        |
| SQL        | `sql`   | `.sql`                        |
| templ      | `templ` | `.templ`                      |

`countTree` in `cmd/size/main.go` takes a file by that table, where today it takes only `.go`. A templ file is
the source of a Go program's HTML, which the templ tool compiles to a `_templ.go` file. That Go file counts as
generated today, and still does.

Of the six new languages, `countTree` takes only a regular file. So a symbolic link named `site.css`, broken or
to a directory, counts as nothing. A regular file that size cannot read stops the command with an error that names
the file, as a Go file does today.

### What size skips

`countTree` and `tally` skip what `style.Skips` reports, as today, and each directory named `node_modules`.
`style.Skips` itself stays, since `go tool style` and `go tool health` read only Go.

They also skip each file and directory that git ignores, a Go file too. For each directory size was given, it runs
this command there, and skips each path the command prints:

```sh
git ls-files --others --ignored --exclude-standard --directory -z
```

- git prints each ignored path below that directory, and a directory once, with a `/` at its end. That is git's own
  reading of every `.gitignore`, of `.git/info/exclude` and of the developer's global excludes file. In
  nxtpcs-clean it prints `bin/`, `kpi.html`, `e2e/node_modules/` and `e2e/playwright-report/`, among others.
- A file that git tracks is never ignored, whatever a `.gitignore` names. size counts it.
- Where the directory is in no repository, the command fails, and size skips nothing more. The same holds on a
  machine with no git. If a directory above still holds `.git`, size then prints one line to standard error, which
  says that it skipped nothing git ignores. So no count changes without a word.
- Where git ignores the directory size was given, size skips nothing more under it. Someone who names `bin` asked
  for its count. `git check-ignore -q` on the directory says so.

The README says each command needs only Go. That stays true, since size runs without git. The README's section
"Run them" gains a sentence: size skips what git ignores, where it finds a repository.

### Which column a line counts in

A Go file counts as today. For a file of the other six languages, the first of these that fits:

- generated: the file's name holds `.min.` before its extension, such as `lib.min.js`. Each line of the file that
  is not blank counts as generated, a comment too. No scanner reads the file.
- test: the file's name holds `.test.` or `.spec.` before its extension, such as `cart.spec.ts`. Or a directory between
  the repository's root and the file is named `test`, `tests` or `e2e`, such as `tests/browser/helper.ts`. The root is
  the nearest directory, from the one size was given upward, that holds `.git`. So a file has the same column when size
  runs inside `tests/browser`, and a checkout under `~/test` changes nothing. Where no directory holds `.git`, the root
  is the directory size was given. gavel holds four such files, of 418 lines, and nxtpcs-clean holds 14 under `e2e`, of
  790 lines. `isTest` in `cmd/size/comments.go`, with its rule of a directory whose name ends in `test`, stays for Go
  alone.
- code: the rest.

Its comment lines count in the comment column, unless the file is generated. No file of the six counts as fake or
bench, and none is an example.

### Which line is code, and which is comment

The rule of today's doc holds in each language: a line with any code is code, and a line with only a comment is
comment. A blank line counts only inside a block comment or a string that spans lines. Each language's scanner knows
only this much:

- JavaScript and TypeScript: `//` to the line's end and `/* */` are comments. A string in `'` or `"` ends at the quote
  or at the line's end. A template literal spans lines, and ends at its own backtick. A `${` inside one starts code,
  which runs to the brace that matches it, and may hold a string, a comment or another template literal. So the scanner
  keeps a stack of open literals. odh builds its HTML from such nested literals. In a string or a template literal, a
  backslash takes the next character with it, so `'\''` is one string. Every other `/` is code.
- CSS: `/* */` is the only comment. A string in `'` or `"` ends at the quote or at the line's end, and a
  backslash takes the next character with it.
- SQL: `--` to the line's end and `/* */` are comments, and a `/* */` nests, as PostgreSQL reads one. A string
  in `'` spans lines. Inside one, `''` is a quote and no backslash escapes, but in a string that starts `E'`,
  `\'` is a quote too. A name in `"` is read as a `'` string is. The text between two matching dollar quotes,
  such as the `$$` or `$body$` around a function's body, is one unit. Inside the unit, `--` and `/* */` are
  comments, a `'` opens no string, and only the matching dollar quote ends it.
- HTML: `<!-- -->` is a comment, and so is a Go template's `{{/* */}}`, with `{{-` or `-}}` too. First
  replace each template's comment with spaces, and keep its newlines, and mark its lines as comment. Neither the
  tokenizer nor a scanner then reads it, so a tag named inside one opens no element, and one inside a `<script>`
  is no JavaScript. Then find each `<!-- -->`, and the text of
  each `<script>` and `<style>` element, with the `Tokenizer` of `golang.org/x/net/html`. Its tokens' raw bytes
  cover the file with no gap, so each token's line follows from the newlines before it. The text of every
  `<script>` element goes to the JavaScript scanner, and that of a `<style>` element to the CSS scanner. A line
  that lies wholly inside the element counts as that language's code or comment. The line of the opening tag and of
  the closing tag is HTML. Take the lines from the file's bytes, and use the tokens only to mark those ranges. Every
  line outside them that is not blank is HTML code, also after a tag that never closes, where the tokenizer stops.

- templ: `//` to the line's end, `/* */` and `<!-- -->` are comments. A string in `'` or `"` ends at the
  quote or at the line's end, and a backslash takes the next character with it. A raw string in backticks spans
  lines. The scanner knows no more of templ or of Go than that. nxtpcs-clean's `.templ` files hold 1,155 lines
  that start with `//`, and none with `<!--`.

`capture/visible.go` already reads HTML with the same module, by `html.Parse`. Its walker cannot serve here: a
parsed `html.Node` holds no line, and the walker drops each `<script>` and `<style>` element. So size shares
the module with package capture, and not the walker. `go.mod` requires the module already. Add the row
`"cmd/size": {"golang.org/x/net/html"}` to `outside` in `arch_test.go`, with its reason. It names the package,
not the whole module, and `outside` gains no other row.

No scanner of the six returns an error. A block comment, a template literal, a SQL string or a dollar-quoted unit
that never closes runs to the file's end. Inside a `<script>` or a `<style>` element, it runs to the element's
end. A Go file with an unclosed string or comment stops the command, as today.

One form miscounts, and the package doc says so. A regular expression in JavaScript or TypeScript may hold a
backtick or `/*`. The scanner then reads a template literal or a comment from there to the next backtick or
`*/`. A search of odh, eidos, gavel and nxtpcs-clean found no such line. A quote in a regular expression spoils
its own line at most, since a string ends at the line's end.

Put the six scanners, and the table of extensions, in a new file, `cmd/size/languages.go`.

### What the command prints

Each Then reads these forms:

- `go tool size` prints today's table, with the same headings. The row of a directory's own files is named `*`,
  or `order/*` under a root named order, where today it is `*.go` and `order/*.go`. test% and comment% count every
  language.
- `go tool size -languages` prints the same rows, with the headings `go`, `js`, `ts`, `html`, `css`, `sql` and `templ`,
  in that order. Each cell is the code lines of that language, so each row adds up to its number in the code column.
- `go tool size -comments` prints today's nine columns, then a tenth, `non-go`. It counts each comment line of a
  file of the six new languages that is not generated, in a test file or not. The comment lines inside a
  `<script>` or a `<style>` element count there too.
- `go tool size -comments -languages` prints the usage to standard error and exits 2, as an unknown flag does. The
  usage line becomes `usage: go tool size [-comments | -languages] [directory ...]`.

### Docs

The package doc of `cmd/size` changes in these places:

- It opens with "counts the lines of Go, JavaScript, TypeScript, HTML, CSS, SQL and templ". Its first sample shows a row
  with a front end, and the row `*` in place of `*.go`.
- It states the table of extensions, and gives a sample of `-languages`.
- The paragraph on what size skips names `node_modules`, and what git ignores.
- It states, in a line each, the rules of "Which column a line counts in" and of "Which line is code, and which is
  comment" above, with the one form that miscounts.
- The sample of `-comments` gains the `non-go` column, and its row `*.go` becomes `*`. The text under it
  describes `non-go`, and no longer calls example the last column.
- Its last paragraph says that only what a Go file holds stops the command.

In the README:

- In the sample of `go tool size .`, the row `*.go` becomes `*`.
- The line of the first table for `go tool size` names the languages.
- "Run them" says that size skips what git ignores, where it finds a repository.

### Tests on main that this work breaks

- `TestCommand` in `cmd/size/main_test.go` writes `cmd/size/testdata/shown/TestCommand.txtar`. Its rows
  `order/*.go` become `order/*`, and its help shows the new usage line. Add a capture of `-languages`, and one of
  `-comments -languages`, so the root's `TestShown` passes. A capture holds whatever the command printed, so
  `TestCommand` also fails unless `-comments -languages` exits 2. The acceptance tests hold the tables' numbers.
- `TestReport` in the same file expects the `-comments` table without the `non-go` column. That table's expected
  text gains only the `non-go` column: its heading line ends `  example  non-go`, and each row gains one number,
  right-aligned under it. The usual table's expected text stays as it is. `TestReport` gains the `-languages`
  table of the same rows, as a third case with its whole expected text.
- The build adds a table test of each scanner beside `TestLines`. Its rows hold an escaped quote in a string, a
  template literal over several lines with an apostrophe in a nested one, a template's comment inside a
  `<script>`, a nested SQL comment, an apostrophe inside a dollar-quoted unit, an HTML tag
  that never closes, and a file with CRLF line ends.

## Alternatives Considered

### A column for each language beside today's columns

- **Pros**: One run shows the front end beside the Go. Today's numbers stay as they are in every project.
- **Cons**: The Go columns split lines by role, and the new columns split them by language. A TypeScript test, or a
  CSS comment, then has no column of its own role.
- **Reason for Rejection**: The developer picked one meaning for each column, on 2026-12-23. A line of TypeScript is
  code, test or comment as a line of Go is.

### -languages prints a row for each language

- **Pros**: Each language gets its own test%, generated and comment numbers. `report` prints one form of table.
- **Cons**: It shows no directory. To find which directory holds the CSS, someone runs it on each.
- **Reason for Rejection**: The developer picked the table that shows each directory, on 2026-12-23. `-languages`
  then splits the code column as `-comments` splits the comment column.

### A line inside a script or a style element counts as HTML

- **Pros**: The html column is the size of the `.html` files.
- **Cons**: The js and css columns leave out inline code. In odh's `mcp/card.html`, 203 of 311 lines sit inside a
  `<script>` element, and 93 inside a `<style>` element.
- **Reason for Rejection**: The developer picked the count by language, on 2026-12-23, to judge a front end's size.

### A templ file counts under html

- **Pros**: One column holds the markup of every project, whether it writes `.html` or `.templ`.
- **Cons**: A `.templ` file holds Go too: a package clause, imports, `if` and `for`, and calls.
- **Reason for Rejection**: The developer picked a column of its own for templ, on 2026-12-23.

### size reads each .gitignore by itself

- **Pros**: size runs no program but itself.
- **Cons**: git's rules span nested `.gitignore` files, patterns that take a path back, `.git/info/exclude` and a
  global excludes file. A second reader of them can disagree with git.
- **Reason for Rejection**: The developer asked to skip what `.gitignore` names, and git is what decides that.

### A scanner that knows a regular expression in JavaScript

- **Pros**: A regular expression that holds a backtick or `/*` no longer miscounts the lines after it.
- **Cons**: A `/` is a division or the start of a regular expression by what stands before it. The scanner would
  need that list.
- **Reason for Rejection**: A line with a regular expression is code either way. A search of odh, eidos and gavel
  found no regular expression that holds a backtick or `/*`, and neither did one of nxtpcs-clean.

### A parser of each language, such as tree-sitter

- **Pros**: It reads each language exactly, a regular expression and JSX too.
- **Cons**: tree-sitter's parsers are C, which `go tool size` would need a C compiler to build. The README says each
  command needs only Go.
- **Reason for Rejection**: A count of lines needs only each language's comments and strings.
