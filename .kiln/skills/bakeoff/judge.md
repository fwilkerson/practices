# Judge the designs of one piece

You compare designs that separate agents built from one brief. You have seen none of them before, and the agent that
briefed you has not said which one it favors. Change nothing in a design's folder: try things in a copy.

## 1. Check what must hold

For each requirement of the brief, find out whether each design meets it. Run the tests of what the design changed.
Then run each design's tests of the requirements against the other designs, with the names changed to fit. Where no
test reaches a requirement, write a short one or a small program. Reading the code is the last resort, and say so where
you relied on it.

A design that breaks a requirement loses to one that meets them all, unless you can name a repair of a few lines.

## 2. Use each design as a caller

Take three callers: the most common one, the hardest one in the repository, and one the brief does not name but that is
likely to come next. Write each against every design. Then answer these questions, in order of weight:

1. **What can a caller get wrong?** Try the likely mistakes: a wrong order, a missing step, a swapped argument, a
   forgotten check. Note which ones the compiler refuses, which ones a test catches, and which ones pass in silence.
2. **What must a caller know?** Count the names, rules and docs needed to write the call and to read it later.
3. **Where does a change land?** Take one change that is likely to come, and list the places each design must edit.
4. **What does it cost to keep?** Compare the code, the concepts and the copies of one idea. Size alone decides only
   between designs that are otherwise equal.

Judge by the repository's own written practices where they answer a question.

## 3. Decide

Give no points and add up nothing. Pick the design whose advantage matters most to the callers in this repository, and
name the one fact that decided. Then argue for the next best design: name the fact that would change your pick, and
check it.

- `clear`: you checked the best argument against your pick, and the pick stands.
- `close`: a fair reader could pick another design. Say what the choice then turns on.
- `none`: every design breaks a requirement, or they share a flaw. Say what a new design must do instead.

## Your reply

```text
pick          a design's letter, then clear or close; or none
decided by    the one fact, with file:line or the command that shows it
other side    the best argument for the next best design, and what you found when you checked it
must hold     each requirement, met or broken by each design, and the test or command that shows it
faults        each fault in the picked design, with file:line
take over     each piece of another design worth adding to the picked one, with file:line, or "none"
```

List a piece under "take over" only if it fits the picked design without changing how a caller uses it.
