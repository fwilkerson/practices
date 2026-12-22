# Brief: comments and docs worth reading

Start here in a fresh session. The aim is comments and docs that Frank can read in one pass, in practices first, then in
odh and kiln. An earlier session spent a day tuning an agent to repair sentences. That was the wrong goal, so treat its
work as evidence and not as a design to finish.

## What Frank wants

Plain English that gets to the point, with no riddles and no filler. He can read the code. A comment tells him what the
code cannot.

| Text                         | When to write it                                  | What it says                               |
|------------------------------|---------------------------------------------------|--------------------------------------------|
| Public func or type          | Always                                            | Briefly, what it does for the caller       |
| Private func or type         | Only when the code leaves something non-obvious   | That one thing                             |
| Inside a func or a struct    | Only when the code would make a reader ask "why?" | The answer                                 |
| Package doc                  | Always                                            | An overview of the package, with a picture |

- **Errors and empty results:** say when a func fails or returns nothing only when that would surprise the caller. Go's
  library often names an error, as `os.Open` names `*PathError`. Frank sees value in that, and calls it a slippery
  slope.
- **Pictures:** a diagram or a code sample is there because readers switch off at an essay. Frank likes the diagrams in
  our package docs. He has not said that the words around them are good, and finds some too long. odh's
  sandboxes, in `tools/sandbox`, are interactive pictures of the same kind.
- **Intent:** a comment should also tell a later agent what the code was meant to do when it was last changed.

This comment is the kind to get rid of:

```go
// sideOf is what the session at the seat s of f may write.
func (f *fixing) sideOf(s seatName) side {
```

It is built from the code's own names, so only a reader who already knows the code can follow it. The func is private
and short, so it may need no comment at all.

## What you may change

Anything. Frank owns practices, odh and kiln, and uses them to learn how to get the most from agents. He is fine with
deleting every comment and building up again, or throwing out large parts of the docs. Use practices as the testing
ground. Commit locally, and ask before you push or tag.

## Where things stand

Counts from 2026-12-21, without generated code:

|                                          | practices | odh     | kiln    |
|------------------------------------------|-----------|---------|---------|
| Lines of Go                              | 8,610     | 81,458  | 49,998  |
| Words of comments and package docs       | 15,237    | 172,069 | 101,420 |
| Private funcs that have a comment        | 92%       | 80%     | 85%     |
| Public funcs that have none              | 0         | 226     | 30      |
| Longest package doc, in words            | 956       | 3,026   | 11,995  |

For scale, the package doc of `os` is about 250 words, and that of `context` about 380.

Our own rules cause some of this. In [`guide.md`](guide.md), "Docs are the contract" asks for each limit, timeout and
interval in the package doc. No rule says that a private func needs no comment.

These local commits are not pushed, so keep or drop them:

- [`prose.md`](prose.md) is an agent that judges text, and corrects the comments it fails. It asks how to fix a comment
  before it asks whether the comment should exist.
- `guide.md` has three short rules for comments in place of ten.
- `go tool prose` has `-labels` and `-score`, which compare the agent's verdicts with Frank's.
- [`naming.md`](naming.md) lists names that mislead, for later work on naming.

## What the earlier session learned

- **Asking for less gives less.** With ten rules, Sonnet 5.6 wrote 55 words a comment. With "say what the thing is for,
  in one or two short, plain sentences, as you would tell a colleague who has the code open", it wrote about 30.
- **Shorter comments leave facts out.** A checking agent said so, but it counted every missing fact, not only the
  surprising ones.
- **An agent that has read the code forgives a riddle.** On the same 24 comments, the agent failed 7 and 8 with the
  whole repository open. It failed 12 and 16 when it saw only the comment and the code it sits on.
- **Agents fall back on the code's names.** Rules that reward precision make this worse. One "corrected" comment read
  "It is the zero side for a spec's one build session."
- **A bad name causes a bad comment.** The comment tries to explain the name. Renaming may beat rewording.
- **Regular expressions that look for riddles did not help.** They marked 7 of 34 bad comments.
- **Sonnet 5.6 and Opus 5.6 judged about equally well,** and Sonnet cost less. Which one writes better is open.

## Traps

- [`labels.md`](labels.md) and [`holdout.md`](holdout.md) judge sentences. They do not say whether a comment should
  exist. Many of the labels are Claude's, marked "Label (Claude)", and only three items of `holdout.md` have a note
  from Frank. A high score on them is not the goal.
- Run-to-run noise is about 2 items of 37. Small gains there mean nothing.
- A Claude that checks another Claude's comments rewards detail. Frank's own reading is the test.
- Some comments are code: `//go:` directives, `//prose:internal`, and the Output of an Example. `repotest.Facts` ties
  sentences of a package doc to tests, so a deleted sentence can fail one.
- Frank tires of labeling. Show him a few real files, before and after, and let him react.

## A way to start

This is a suggestion. Look for something simpler first.

1. Pick one small package of practices, and delete its comments.
2. Add back only what the table above calls for. Rename a thing where a better name removes the need for a comment.
3. Show Frank the package before and after, and take his reaction as the result.
4. When he likes it, write down the shortest rule that gets a fresh agent to the same place. Try it on a second package.
5. Only then decide whether an agent needs to judge comments at all, or whether the rule is enough.

## What Frank said about capture

Package `capture` was the first one reworked. These are his reactions, as evidence for a rule. They are not yet a rule.

| What he read                                           | What was wrong                                               | What replaced it                                             |
|--------------------------------------------------------|--------------------------------------------------------------|--------------------------------------------------------------|
| "its states replace the ones in its capture"           | Two possessives with different owners, and a word we made up | "Text and Page write the file ..., over any earlier version" |
| "A failed test may have stopped before it showed ..."  | It raised a doubt about a line that was clear without it     | Nothing                                                      |
| "Rename a finished file into place"                    | "Place" is nowhere on the page                               | "Write a temporary file, then move it to path"               |
| "A new modification time would make go test rerun ..." | The reason, with no word on what the check does              | "Don't rewrite an unchanged file: when ..."                  |
| "a value in one of groups 2 to 4"                      | It explained the regular expression, not what it finds       | "one attribute of an HTML tag, such as hidden"               |
| "Replace an id ... before you pass the text"           | "Pass" has two meanings, and the purpose was missing         | "An id or a time would change the file on every run."        |

He liked the comment on `inputLabel`: he read it in one pass, and it was clear what the func does.

A reader should know a package from its name, its public funcs and perhaps its doc, and rarely open the code.

## The first trial of a rule

A fresh Opus 5.6 agent at medium effort reworked `internal/style` from this rule and the example of `capture`. It took 5
minutes and cost $1.41. The rule is not in `guide.md` yet:

- Give every package and every public name a doc. Comment private code only where it would make a reader ask "why?",
  and answer that.
- Before you explain code, try to remove the need: a better name, a package from Go's library or `golang.org/x`, or
  less code.
- Say what the code does, or what the reader must do, and then why. For code that guards against a problem, say when
  the problem happens.
- Use the plain word for an action, and name the idea that explains it, such as "cached". Leave no "it", "its" or
  made-up term for the reader to work out.
- Show a line of code where it says more than a sentence.
- Never guess a reason. Give one that the code, a test or the history holds, or none.

In place of the guide's rule on each limit and timeout, it read: "After the sample, a package doc says only what would
surprise a caller."

What Frank said about the result:

| What he read                                                     | What was wrong                                        |
|------------------------------------------------------------------|-------------------------------------------------------|
| "checks Go source by the rules of go tool style"                 | It named another tool, and not what the package finds |
| "Call [Generated] first to leave such a file out, or ... [Walk]" | The usual way came last, and no code showed the other |
| "Check uses path only to name the file"                          | Roundabout. "Check only uses path to name the file"   |
| "it always ends at an empty one, so yield an empty line ..."     | The rule, with no word on what goes wrong without it  |

He liked the example in the comment on `checks`: "as in err := f(); if err != nil". He is fine with a name in brackets,
which Go's doc tools turn into a link, if every package does it.

## Opus at medium against Sonnet at high

Two fresh agents of each model reworked `cmd/health` from the same rule, which also said to open with what the package
does, and to put exported names in brackets. Frank read the first of each, blind.

|                                   | Opus 5.6, medium | Sonnet 5.6, high |
|-----------------------------------|------------------|------------------|
| Cost of a run                     | $1.46, $1.46     | $0.78, $1.07     |
| Minutes, with all four at once    | 8.8, 4.6         | 6.6, 5.3         |
| Bugs reported unprompted          | 1, 1             | 3, 3             |
| Bugs reported when asked          | 6, 8             | 7, 8             |
| Notes from Frank on the first run | 7                | 6                |

He preferred the package doc of Opus. Its table and its example of a cost showed what Sonnet's put in sentences. Both
Sonnet runs changed a doc to match a bug, and said so only when asked.

What he stumbled on, in both:

- "generated files, which no person edits" states what every developer knows.
- "but for names and literals", "are no duplicate" and "do not tell two bodies apart" are not how a person writes.
- "The inner && costs 1" made him work out which one is inner. "The && in the parentheses" does not.
- A comment on a map said what it holds, and left out what happens to a second function with the same key.

He liked each comment that held an example, such as "Both a += 1 and b += 2 give IDENT += INT ;".

Keep the line that asks the agent to report bugs and needless code.
