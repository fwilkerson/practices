---
# This skill settles a design by building it more than once. kiln init wrote it, and it is the project's now: change
# any line to make it your own.
name: bakeoff
description: Settles a design that would be hard to undo, such as an exported API that many callers will use. Three agents each build it from a different starting point, and two fresh judges pick one by what they can show. Use it when the developer asks for several designs, or when a spec says that a piece gets a bakeoff.
argument-hint: "<the piece to design>"
---

# Hold a bakeoff

A first design hides its own weak points, since nothing stands beside it. In a bakeoff, several agents build the same
piece apart, and judges compare the results by using them.

One design is enough for a bug fix, for a piece that copies a pattern the repository already has, and for a choice that
is cheap to change later.

## 1. Write one brief

Write it to a file that each agent below reads:

- the problem, and each caller today by file and line
- what must hold: each requirement as something a test could check, and each behavior that must not change
- what the developer said matters most here, if they said

Leave out your own design, and any design the developer leans to. A requirement that you think of only after you read
the designs goes to the developer. Never hand it to the judges as if the brief had held it.

## 2. Build the designs apart

Commit your own work first, since a clone holds only commits. Then make one directory with
`mktemp -d "${KILN_SCRATCH:-${TMPDIR:-/tmp}}/bakeoff.XXXXXX"`. In it, give each design a clone, with
`git clone . <path>`, and an empty folder for its scratch files, so that no agent writes over another's.

Start three agents at once. Give each the brief, its two folders and one starting point, and tell none of them about the
others:

- **The call**: write the line that the most common caller wants to write, then the code that makes it work.
- **The mistakes**: list what a caller could get wrong, then find the design that lets the fewest of them compile or
  run.
- **The least change**: meet the brief with the fewest new names, and the most use of what the repository has.

Hold it with two agents, or with more, when the developer says so. Each one costs a whole build, and judges tell a few
designs apart better than many.

Have each agent write its callers first. It then builds until the tests of what it changed pass, with a test for each
requirement that goes through the interface a caller uses. It commits with
`git -c commit.gpgsign=false commit`, since a sandbox may hide the signing key. Its
reply gives the calls before and after, each exported name, and what it is least sure of.

Where all of them reach the same design, the choice is settled: keep any one, and skip the judges.

## 3. Have two fresh judges pick

Start two agents that have seen no design. Give each the brief, the clones, and [`judge.md`](judge.md) to follow. Name
the designs A, B and C for one judge, and in the reverse order for the other. Never say which starting point a design
had, or which one you favor.

- Both pick the same design: keep it.
- They differ, or both say `close`: ask the developer, with the one fact each judge decided by. In a build, where nobody
  answers, keep the design that is easier to change later, and say so in your last reply.
- Either says `none`: check the flaw it names. If it is real, add it to the brief, and build once more.

## 4. Finish the kept design

Keep the picked design whole, and never blend two interfaces into one. Fix each fault that the judges found. Then add
the pieces that they listed under "take over", one at a time, with the tests passing after each.

Fetch the kept clone's commits, and delete the clones. Record each design not kept, the fact that decided, and what
would change the choice. Write that in the commit message, or in a build's last reply.
