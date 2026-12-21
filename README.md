# practices

A guide to writing and judging Go code, [guide.md](guide.md). Its commands and test helpers hold a project to the
rules a tool can count. A project adds this module to its `go.mod`, and `go test` fails where the code breaks one.

```text
go.mod tool lines     go tool guide        prints guide.md
                      go tool health       scores each file from 10 to 1, by six counted rules
                      go tool style        the rules gofmt leaves out, fixed where it can
                      go tool size         lines of code, test and comment for each directory
                      go tool agentcheck   the rules an agent's last tool call broke, for a Claude Code hook
                      go tool prose        the pieces of text that the prose agent has yet to judge

go run                cmd/adopt            sets a project up with the rest of this table

root test             repotest             one line for each check over the whole repository
package tests         claim                Holds, Must and Diff, for got/want failures
                      capture              Text and Page, the text a test saw the program show its user
```

It needs Go 1.27.2 or later. `go doc -all` on each package is its contract.

## Set a project up

Run `adopt` at the root of a Go module:

```text
$ go run github.com/fwilkerson/practices/cmd/adopt@latest
wrote style_test.go
wrote arch_test.go
wrote README.md
wrote docs/practices.md
wrote docs/guide.md
wrote .claude/agents/prose.md
wrote CLAUDE.md
wrote .claude/settings.json
run go test . at the root, and fix what it finds
```

It also adds this module to `go.mod`, and one `tool` line for each command:

```text
tool (
	github.com/fwilkerson/practices/cmd/agentcheck
	github.com/fwilkerson/practices/cmd/guide
	github.com/fwilkerson/practices/cmd/health
	github.com/fwilkerson/practices/cmd/prose
	github.com/fwilkerson/practices/cmd/size
	github.com/fwilkerson/practices/cmd/style
	golang.org/x/tools/cmd/deadcode
	mvdan.cc/unparam
)
```

The sections below say what each file does. `docs/practices.md` starts with no rule, for the ones your project adds to
the guide.

After an upgrade of this module, run `adopt` again, at the version your `go.mod` names. It writes only what is missing
or behind, and prints each new check that your root tests do not call:

```sh
go run -mod=mod github.com/fwilkerson/practices/cmd/adopt
```

## Run them

Each sample below ran on lines 10 to 21 of this file, `order/order.go`:

```go
// Total is the sum of all of o's items, less the discount if o is paid and has over minItems items, or if isNew is set.
func Total(o Order, discount, minItems int, isNew, staff bool) int {
	sum := 0
	for _, item := range o.Items {
		sum += item
	}
	if len(o.Items) > minItems && o.Paid || isNew {
		return sum - discount
	}

	return sum
}
```

```text
$ go tool guide | head -1
# Writing and Judging a Go API

$ go tool health .
order/order.go:11: Total takes 5 parameters, over 4
order/order.go:16: Total has a condition with 2 of && and ||
 8  order/order.go

$ go tool style -l .
order/order.go:10: a sentence in this comment has more than 25 words. Reword it, and split it only between ideas.
order/order.go:16: the line breaks this rule: a blank line follows a closing brace

$ go tool style .
order/order.go:10: a sentence in this comment has more than 25 words. Reword it, and split it only between ideas.

$ go tool size .
        code   fake   test  bench  generated  comment  test%  comment%
docs       0      0      0      0          0        0      -         -
order     15      0     13      0          0        3    86%       10%
*.go       0      0     12      0          0        1      -        8%
.         15      0     25      0          0        4   166%       10%
```

Health and style -l exit 1 when they find something. Style without -l fixes the formatting and the blank lines in
place, and lists what it left. Each command needs only Go.

## Hold the repository to them

`style_test.go`, at the repository's root, calls most checks of [`repotest`](repotest), each in a line:

```go
package shop_test

import (
	"testing"

	"github.com/fwilkerson/practices/repotest"
)

func TestStyle(t *testing.T)  { repotest.Style(t, "README.md", "docs/practices.md") }
func TestModern(t *testing.T) { repotest.Modern(t) }
func TestGuide(t *testing.T)  { repotest.Guide(t, "docs/guide.md") }
func TestProse(t *testing.T)  { repotest.ProseAgent(t) }
func TestNames(t *testing.T)  { repotest.Names(t, "README.md", "docs/practices.md") }
func TestLinks(t *testing.T)  { repotest.Links(t, "README.md", "docs/practices.md") }
func TestHealth(t *testing.T) { repotest.Health(t, held) }
func TestAgent(t *testing.T)  { repotest.AgentCheck(t) }
func TestDead(t *testing.T)   { repotest.Dead(t) }
func TestParams(t *testing.T) { repotest.Params(t) }
func TestShown(t *testing.T)  { repotest.Shown(t, unshown) }

// held is the score of each file under 10. Each stays until its failures are fixed.
var held = map[string]string{}

// unshown is the count of messages in each file that no capture holds. Each stays until a test shows them.
var unshown = map[string]int{}
```

Each failure names its fix:

```text
$ go test .
--- FAIL: TestGuide (0.00s)
    style_test.go:11: open docs/guide.md: no such file or directory: run go tool guide > docs/guide.md
--- FAIL: TestLinks (0.00s)
    style_test.go:14: README.md:3: the link to docs/guide.md names no file. Fix the path, or drop the link.
--- FAIL: TestHealth (0.10s)
    style_test.go:15: go tool health's scores differ (-held +got):
          map[string]string{
        + 	"order/order.go": "8",
          }
...
```

`repotest.Style` and `repotest.Health` run the commands, so they need the `tool` lines above. `repotest.Style` also
takes the Markdown files to hold to 25 words in a sentence, as `repotest.Names` takes them. `repotest.Context` caps
the words of a file that every Claude Code session loads, such as `CLAUDE.md`.

`repotest.Dead` and `repotest.Params` run two tools of other modules, `deadcode` and `unparam`. Each fails on a func
that nothing reaches, or on a parameter or result that no call needs. Where `go.mod` lacks a tool, the failure names
the `go get -tool` command that adds it. In a module that others import, `repotest.Dead` also lists a func that only
they call, until a test or an Example calls it.

`arch_test.go` is for the rules that only your project has, such as which package may import which. It starts with one
check, `repotest.Outside`, which fails on an import of a module that the table does not list for the package. So someone
writes a row for each new dependency, with a reason:

```go
func TestOutside(t *testing.T) { repotest.Outside(t, outside) }

var outside = map[string][]string{
	// The standard library has no WebSocket.
	"feed": {"github.com/coder/websocket"},
}
```

`repotest.Facts` is the one check a package's own test calls. It holds each number the package doc states to the
code. A doc that says "waits 10 s" fails its test when the constant moves:

```go
func TestFacts(t *testing.T) {
	repotest.Facts(t, map[string]bool{"waits 10 s for a reply": wait == 10*time.Second})
}
```

The project keeps a copy of the guide, so its reviewers and agents read the rules by a path. The `CLAUDE.md` that
`adopt` writes tells agents to read it, and `docs/practices.md`, before they write Go code. Where the project has a
`CLAUDE.md` that does not name the copy, `adopt` leaves that file alone and asks for such a line. Write the copy with
`go tool guide > docs/guide.md`, and run that again after each upgrade of this module. `repotest.Guide` fails until
you do.

## Judge the prose

`.claude/agents/prose.md` is an agent for Claude Code that judges each kind of text as its reader:

- a comment, as a developer who has the code open
- a doc, as a developer who is new to the code
- the text a program shows, as the program's user

It reports each piece that fails, with the test it fails and a replacement where it has one. It changes no file. The
agent that wrote the text takes the replacement or writes its own fix. After two rounds of fixes, it brings what still
fails to you.

`go tool prose` lists the pieces that the agent has yet to judge, so it never judges unchanged text twice:

```text
$ go tool prose . > pieces.txt
$ cat pieces.txt
comment  order/order.go:10  bb795229cb465ee9
doc      README.md:3  485c045bd19a450d
shown    order/testdata/shown/TestRefund.txtar:3  77ab0c9d1e2f3a45
```

Ask Claude Code to run the `prose` agent on the pieces in `pieces.txt`, and save its reply to `reply.txt`. Then record
each piece that it passed:

```text
$ go tool prose -record pieces.txt < reply.txt
2 passed, and are recorded. 1 failed.
```

A line of the list may end with its piece's smells, such as `smells: nested clauses`. `go doc ./cmd/prose` says what
a smell is. After each tool call, `go tool agentcheck` names each comment that smells in a file the call changed,
unless the last commit holds that comment. The agent that wrote it can then reword it before the `prose` agent judges
it.

The next run leaves a piece out until its text changes, or the code a comment is about, or the agent's tests for its
reader. The record lives in your cache directory, so each worktree and session on the machine shares it, and no review
or merge ever sees it. `go doc ./cmd/prose` says what each kind of piece is.

[`labels.md`](labels.md) holds pieces that agents wrote, each with a person's verdict. `go tool prose -labels
labels.md` prints its test items without verdicts, for the `prose` agent to judge. `go tool prose -score labels.md`
compares the agent's replies with the verdicts. Keep a change to [`prose.md`](prose.md) when the agent then fails
more of the person's fails. Drop it when the agent fails any more of the person's passes.

A test shows the agent what the program shows its user, with package [`capture`](capture):

```go
func TestRefund(t *testing.T) {
	out, _ := exec.Command("shop", "refund", "42").CombinedOutput()
	capture.Text(t, "a refund of an order that does not exist", "$ shop refund 42\n"+string(out))
}
```

When the test ends, it writes `testdata/shown/TestRefund.txtar` in its package's directory. Check that file in. Each of
its lines is a piece that `go tool prose` lists, for the agent to judge as the program's user. `capture.Page` takes
the HTML of a page, and keeps the text that a user sees.

`repotest.Shown` fails when a file's count of messages that no capture holds differs from its count in `unshown`. A
message is a string constant that the code passes to text a user sees, such as an argument of `fmt.Errorf`.
`go tool prose -unshown` lists each one:

```text
$ go tool prose -unshown
order/order.go:31: "no order %d"
Show each message in a test, with package capture, or end its line with //prose:internal if no user sees it.
```

`unshown` starts empty, so the first `go test` prints each file's count to hold. Lower a count as your tests show more.

Every project gets the same text, down to a comment line that says so. Write your own rules below that line, under
"This project", such as the words your project gives a meaning, or other text to judge. In a root test,
`repotest.ProseAgent` fails when the text above the line is behind the version your `go.mod` names. `adopt` brings it
up to date, and keeps your rules.

## Check an agent's changes

Claude Code runs `go tool agentcheck` as a hook, before and after each tool call that can change a file, and when a
session would stop. After a call, it reports the style rules that the Go files the call changed now break:

```text
order/order.go:10: a sentence in this comment has more than 25 words. Reword it, and split it only between ideas.
```

It finds an edit that a shell command made, or one in another worktree of the module, and changes nothing. The
problems that `go tool style` fixes wait for the stop. An agent that wants to check its fix runs the same command by
hand. With no hook, `agentcheck` reads no event, and checks the whole module as at a stop.

A project adds its own checks, each run on the changed files:

```go
func TestAgent(t *testing.T) { repotest.AgentCheck(t, "go tool layout -l") }
```

`repotest.AgentCheck` fails while `.claude/settings.json` lacks the hook entries, and prints them to paste. `adopt`
writes them with no check of the project's own.

## Check a result in a test

Package [`claim`](claim) writes a check in Go's got/want form:

```go
func TestTotal(t *testing.T) {
	o := order.Order{Items: []int{3, 4}, Paid: true}
	got := order.Total(o, 2, 1, false, false)
	if !claim.Holds(got == 5, len(o.Items) == 2) {
		t.Errorf("Total = %d; want 5", got)
	}
}
```

`claim.Must` stops a test on a setup error, and `claim.Diff` returns how two values differ.

## License

Copyright 2026 Frank Wilkerson. Licensed under the Apache License, Version 2.0, in [LICENSE](LICENSE).
