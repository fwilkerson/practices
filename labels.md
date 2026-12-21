# Labels for the prose agent

Each piece below is text an agent wrote. Label each one as its reader would: write pass or fail after "Label:", and a
few words of why if you like.

- A comment: you are a developer with the code open. Fail it when it is false, stale, says only what the code says, or
  you cannot tell what it claims.
- A doc: you are a developer new to the code. Fail it when it is false, not needed, or you could not act on it.
- Shown text: you are the user of the program. Fail it when it is false, uses a word you would not know, or leaves you
  without a next step.

The agent's verdicts are left out on purpose.

Each item's first lines are for `go tool prose -labels`. Use is example for an item that the agent's text quotes, test
for one held back to score the agent, and skip for one out of scope. Piece is the first words of the text being judged.
It picks one piece when the block shows several. Verdict is the label, as pass or fail.

## 1. comment: kiln/internal/proc/keeper_linux_test.go:15

Use: example
Piece: TestKeeperEndsOrphan holds
Verdict: fail

```go
// TestKeeperEndsOrphan holds that no orphan of a session outlives RunSession. The orphan leaves the group of its
// shell, which exits at once, so only the keeper leads to it.
func TestKeeperEndsOrphan(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	script := `setsid sh -c 'echo $$ >pid.new && mv pid.new pid; exec sleep 600' >/dev/null 2>&1 &
until [ -e pid ]; do sleep 0.01; done`
	if err := RunSession(t.Context(), Command{Path: "/bin/sh", Args: []string{"-c", script}, Dir: dir}); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "pid"))
	pid, atoiErr := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err := errors.Join(err, atoiErr); err != nil {
```

Label: Fail -> "The orphan leaves the group of its shell, which exits at once, so only the keeper leads to it" Perhaps
I don't know the domain well enough here, but "group of its shell" means nothing to me. "which exists at once" means
nothing to me and same shit with only the keeper leads to it. WTF does this even mean. If I had the entire code, and I
knew what keeper and orphan meant, perhaps its more understandable.

## 2. comment: odh/cmd/odh/debug.go:31

Use: example
Piece: The pprof and expvar
Verdict: pass

```go
	expvar.Publish("gc", expvar.Func(gcVars))
	mux := http.NewServeMux()
	mux.Handle("/debug/", http.DefaultServeMux) // The pprof and expvar packages register their handlers there.
	mux.HandleFunc("GET /debug/flight", func(w http.ResponseWriter, r *http.Request) {
		n, err := fr.WriteTo(w)
		switch {
		case err == nil:
		case n == 0:
			http.Error(w, err.Error(), http.StatusInternalServerError)
		default:
			log.ErrorContext(r.Context(), "the flight recorder's trace broke off", "bytes", n, "err", err)
		}
	})

	return mux, nil
```

Label: Pass

## 3. comment: odh/modules/delivery/delivery.go:104

Use: test
Piece: Bounds declares the bound
Verdict: pass

```go
// Bounds declares the bound of each field that a caller sets. ReadyBy is a time, which needs none.
func (c *RequestCmd) Bounds() bound.Fields { return bound.Fields{tip.At(&c.Tip)} }

// ReadyCmd moves the order's ready-by time earlier. A later time changes nothing. Either way, while the delivery's
// status is booking, booked or assigned, its partner is sent the delivery's ready-by time.
type ReadyCmd struct {
	Ref
	ReadyBy time.Time `json:"ready_by"`
}

// DispatchCmd books a partner for an unbooked delivery, once the time to book it has come. Otherwise, it stores
// nothing, and retries each partner call the delivery has no answer to.
type DispatchCmd struct {
```

Label: Pass

## 4. comment: kiln/docs_test.go:76

Use: example
Piece: prose does it for the second pass
Verdict: fail

```go
// block matches a fenced code block, with both of its fences.
var block = regexp.MustCompile("(?s)\n```.*?\n```")

// prose does it for the second pass.
func prose(markdown string) string { return block.ReplaceAllString(markdown, "") }

// words is how many words text holds, where spaces part the words.
func words(text string) int { return len(strings.Fields(text)) }

```

Label: Fail - "prose does it for the second pass." no clue what value this adds and if the block regex is the first pass

## 5. comment: kiln/internal/git/git.go:509

Use: test
Piece: stamp sets file's time
Verdict: fail

```go
// stampEpoch is the time a stamp counts from, the start of the year 2000, in Unix seconds.
const stampEpoch = 946684800

// stamp sets file's time from id. Its first 32 bits count seconds from stampEpoch, eight years at most.
func stamp(file, id string) error {
	seconds, err := strconv.ParseInt(id[:min(7, len(id))], 16, 64)
	if err != nil {
		return fmt.Errorf("git's ID %q of %s: %w", id, file, err)
	}

	at := time.Unix(stampEpoch+seconds, 0)
	return os.Chtimes(file, at, at)
}
```

Label: Pass

Verdict changed to fail (approved 2026-12-21): "first 32 bits" was a planted fault; the code reads 7 hex digits, 28
bits.

## 6. comment: odh/web/internal/handler/counter.go:17

Use: test
Piece: Pair is GET /pair
Verdict: fail

```go
// Pair is GET /pair, the link an operator opens on a new tablet. Gate.Pairing has stored the tablet's secret in
// __Host-tablet. Pair redirects to /counter with a 303, so the secret leaves the address bar, and returns nil.
func (s Site) Pair(w http.ResponseWriter, r *http.Request, _ gate.Tablet) error {
	http.Redirect(w, r, "/counter", http.StatusSeeOther)
	return nil
}

// Counter is GET /counter, the restaurant's tickets and its stock.
func (s Site) Counter(w http.ResponseWriter, r *http.Request, t gate.PairedTablet) error {
	c, err := t.Counter()
	if err != nil {
		return err
	}

```

Label: Mostly Pass but reading it I would have question "why" for this statement "so the secret leaves the address bar,
and returns nil"

Verdict changed to fail (approved 2026-12-21): "and returns nil" restates the code.

## 7. comment: odh/tools/sandbox/orderflow/trace.go:147

Use: example
Piece: reacts returns send
Verdict: fail

```go
// reacts returns send, an endpoint named cmd, as a subscription's handler reaches it. Each call under a handler's
// span waits lag, notes an event Step, and takes Hop to arrive. A call that fails then notes a refused Step. A call
// during which no store appended an event notes an idle Step.
func reacts[Req, Resp any](
	n *node,
	cmd string,
	send func(context.Context, Req) (Resp, error),
) func(context.Context, Req) (Resp, error) {
	return func(ctx context.Context, req Req) (Resp, error) {
		sp, ok := ctx.Value(spanKey{}).(*span)
		if !ok || sp.sub == nil {
			return send(ctx, req)
		}

		t := sp.sub
```

Label: Mixed, when i look at this file in goland I can hover on the go names like Hop, lag, Step for the additional
context. This helps. However, I think the language is not clear here. "notes an event Step" wtf is "notes". It's used
consistently so perhaps it makes sense in the greater context.

## 8. comment: odh/node/ports.go:92

Use: test
Piece: newOrders builds
Verdict: fail

```go
// newOrders builds order's service on c.Stores. newOrders returns order's port, its feed of tickets, and the checks
// for a changed counter and a changed order. The service calls p's menus, merchants, payments and deliveries.
func (p ports) newOrders(
	ctx context.Context,
	c Config,
) (order.Port, orderservice.Tickets, order.CounterChanged, order.Changed) {
	return orderservice.New(ctx, orderservice.Deps{
		Log:               c.Log.With("module", "order"),
		Menus:             p.menus,
		Merchants:         p.merchants,
		Payments:          p.payments,
		Deliveries:        p.deliveries,
		Taxes:             c.World.Taxes,
		Messenger:         c.World.Messenger,
```

Label: Pass - though I don't know if this comment is too helpful. The code tells me much of this.

Verdict changed to fail (approved 2026-12-21): needed, by the label's own note that the code says most of it.

## 9. comment: odh/modules/order/internal/model/counter_test.go:22

Use: test
Piece: ticketSetAside marks
Verdict: pass

```go
	// ticketSetAside marks that staff cleared the ticket. A delivery's cleared ticket leaves the board.
	ticketSetAside = model.TicketSetAside{OrderID: ticketed}

	// ticketSwitched follows a delivery's switch to pickup. The ticket otherwise shows the order as it was submitted.
	ticketSwitched = model.TicketMoved{OrderID: ticketed, ReadyBy: readyBy, Mode: "pickup"}

	// readySwitched follows a switch to pickup after the order was made. The ticket stays ready, at its ready-by time.
	readySwitched = model.TicketMoved{OrderID: ticketed, ReadyBy: readyEarly, Ready: true, Mode: "pickup"}

	// opened is the private feed's event for the submitted order, which the counter lists.
	opened = model.TicketOpened{RestaurantID: bistro, OrderID: ticketed, AcceptBy: acceptBy, Ticket: ticket}
)

```

Label: Pass

## 10. comment: kiln/internal/scenariotest/claude_session.go:90

Use: example
Piece: admitClaude records
Verdict: fail

```go
// admitClaude records the call args make, and answers its session. It refuses the call as Claude Code would.
func admitClaude(args []string) (*claudeSession, error) {
	work := os.Getenv("WORK")
	if work == "" {
		return nil, errNoWork
	}

	flags := parseClaudeFlags(args)
	call, err := flags.newCall(args)
	if err != nil {
		return nil, fmt.Errorf("scripted claude: %w", err)
	}

```

Label: Mixed - how does args make a call... could be me misunderstanding or could be poor word choice.

## 11. comment: odh/internal/aggregate/changed.go:146

Use: test
Piece: tail reads the store's events
Verdict: fail

```go
// tail reads the store's events after the Position after, one page at a time. It calls read with each page and the
// error of the store's Read. After a page shorter than followPage, it waits followEvery before the next read. It
// returns when ctx is done.
func tail(
	ctx context.Context,
	store eventstore.Store,
	after eventstore.Position,
	read func([]eventstore.Recorded, error),
) {
	for {
		records, err := store.Read(ctx, after, followPage)
		read(records, err)
		if len(records) > 0 {
			after = records[len(records)-1].Position
		}
```

Label: Pass: Again relies on context I have via hover in goland which is fine. Though what value it offers compared to
what the code already tells me is questionable. If this were a public function I could accept this because it would
contribute to the larger go doc.

Verdict changed to fail (approved 2026-12-21): "after the Position after" stutters.

## 12. comment: odh/uat/refund_test.go:129

Use: example
Piece: weekLasts skips
Verdict: fail

```go
// weekLasts skips t when the merchant's week ends within a minute. A hand-over could then land in one week, and what
// the test records or reads after it in the next.
func weekLasts(t *testing.T) {
	t.Helper()
	zone, err := time.LoadLocation(uattest.TimeZone)
	claim.Must(t, err)

	now := time.Now().In(zone)
	if next := now.Add(time.Minute); now.Weekday() == time.Sunday && next.Weekday() == time.Monday {
		t.Skip("the merchant's week ends within a minute, which would move the test's entries into the next week")
	}
}

```

Label: Fail: I also think the function name is poor here. The week lasts... makes me think "time"

## 13. comment: kiln/internal/tui/draw.go:796

Use: test
Piece: verdict says whether a gate passed
Verdict: fail

```go
// verdict says whether a gate passed, and whether it was the landing's. Its mark and color say whether the gate went
// as kiln wanted.
func (t theme) verdict(g *Gate) string {
	said := map[bool]string{true: "passed", false: "failed"}[g.Passed]
	if g.Passed == g.MustFail {
		said = t.failed.Render("✗ " + said)
	} else {
		said = t.passed.Render("✓ " + said)
	}

	if g.Landing {
		said += " · landing"
	}

```

Label: Pass

Verdict changed to fail (approved 2026-12-21): "whether it was the landing's" leaves a word out, as #29 does.

## 14. comment: kiln/internal/crash/conflict_test.go:57

Use: test
Piece: landingRun matches
Verdict: fail

```go
// landingRun matches the record of an accepted landing whose code session's run kiln marked.
var landingRun = regexp.MustCompile(`"accepted":"set".*"from":"set"|"from":"set".*"accepted":"set"`)

// fixPrompts lists the prompt of each call of a fix's session, in the order its records sort.
func (s *scratch) fixPrompts() []string {
	prompts, _ := filepath.Glob(filepath.Join(s.work, scenariotest.ClaudeCallsDir, "fix", "*", "*",
		scenariotest.ClaudePromptFile))
	return prompts
}

// conflict is the flow of a fix that waits for the developer. The developer then changes, on main, the line the fix
// changed. kiln accept meets the conflict, and sends it to the fix's session.
var conflict = flow{
```

Label (Claude): Fail - "whose code session's run kiln marked" stacks three possessives into a riddle. Which run, marked
how?

## 15. comment: kiln/internal/hometest/hometest.go:106

Use: test
Piece: gitConfig turns off
Verdict: pass

```go
// gitConfig turns off automatic maintenance, which a commit would start in the background.
const gitConfig = "[maintenance]\n\tauto = false\n"

```

Label (Claude): Pass - says what the setting does, and why: a commit would otherwise start maintenance in the
background.

## 16. comment: odh/web/web.go:343

Use: test
Piece: Now is the clock
Verdict: fail

```go
	// Now is the clock that shows whether a restaurant is open. It also says when a cached page goes stale with no
	// event.
	Now func() time.Time
	// ETagKey signs each page's ETag. Every node needs the same key. Otherwise, a browser that moves to another node
	// reads its whole page again.
	ETagKey []byte
	// GuestKey derives the diner's secret in a take-over. Every node needs the same key. Otherwise, a take-over posted
	// twice fails.
	GuestKey []byte
	// Limit is the most pages in flight on the node. Past it, a page gets a 503 at once. The polls, the style and the
	// scripts are never counted, as Load says.
	Limit int64
	// Log receives a warning for each internal error that a page meets. The page then fails, or renders without the
	// part that failed.
```

Label: Fail - agreed with Claude. I don't know what "with no event" means, or whether it is relevant. Agents pile on
information that may not be needed: over-explaining, or trying to be too clever. Keep it simple. By comparison the
ETagKey comment is great, very clear. GuestKey's wording is fine.

## 17. doc: kiln/docs/practices.md:81

Use: test
Piece: Once the spec is accepted
Verdict: fail

```text
## Acceptance tests

- Once the spec is accepted, its scenarios fold into `uat/testdata/<feature>/`. A feature is something the developer
  does, such as review a build. Name a folded scenario for what it shows. From then on it follows the product, not
  the retired spec's wording or numbers.
```

Label (Claude): Fail - "From then on it follows the product, not the retired spec's wording or numbers." "Follows the
product" means nothing until you guess it: change the scenario when the product changes.

## 18. doc: kiln/CLAUDE.md:71

Use: test
Piece: Commits: [Conventional
Verdict: fail

```text
## Rules

- Commits: [Conventional Commits](https://www.conventionalcommits.org), `type(scope): summary`, imperative and under
  72 characters. The body says why. `go test ./...` passes at each commit. In a session the developer runs, commit each
  change to main as soon as it passes, without asking. A session kiln runs commits on its branch, as kiln's
  contract says. Never push.
```

Label (Claude): Fail - "commit each change to main as soon as it passes" read as each edit, and caused a commit after
every answer in a /shape session (friction log, 2026-12-20). The sentence has since been deleted.

## 19. doc: kiln/CLAUDE.md:10

Use: test
Piece: `.kiln/specs/<name>.md`: a spec
Verdict: fail

```text
## Where things are

- `.kiln/specs/<name>.md`: a spec. With Status Proposed it is a plan, a starter `/shape` takes up later; build only
  the approved spec kiln names. Its Given, When, Then text is the developer's: never change it.
```

Label (Claude): Fail - "it is a plan, a starter /shape takes up later; build only the approved spec kiln names" chains
an appositive and a clause with no subject. "Starter" is never defined.

## 20. doc: practices/README.md:53

Use: test
Piece: The sections below say
Verdict: fail

```text
## Set a project up

The sections below say what each file does. `docs/practices.md` starts with no rule, for the ones your project adds to
the guide.
```

Label (Claude): Fail - "starts with no rule, for the ones your project adds to the guide" stutters. Plain:
docs/practices.md starts empty; your project's own rules go there.

## 21. doc: odh/.claude/skills/sandbox/SKILL.md:151

Use: test
Piece: Tell a fault as the event
Verdict: fail

```text
## 4. Write the sections

- Tell a fault as the event that it stands for in a deployment, in the words of the act that the step asks for. A
  menu that says Stop and Start needs a sentence that says so: "A deploy stops the server that runs payment-order, and
  starts it again a moment later." The subject of each sentence is a person, a part of odh or an outside system, and
  never the section or the page.
```

Label (Claude): Fail - "Tell a fault as the event that it stands for in a deployment, in the words of the act that the
step asks for." Clauses stacked four deep. The example after it is the only part a reader gets.

## 22. doc: kiln/docs/practices.md:20

Use: test
Piece: `.claude/agents/prose.md` "Which doc
Verdict: fail

```text
## Docs are the contract

- `.claude/agents/prose.md` "Which doc holds a rule" says where a rule of how kiln behaves goes. The `prose` agent
  judges by it, and a writer follows it.
```

Label (Claude): Fail - "says where a rule of how kiln behaves goes" stutters. "a writer follows it" names no one.

## 23. doc: kiln/README.md:53

Use: test
Piece: A build writes one automated test
Verdict: fail

```text
### 1. The answer is printed

A build writes one automated test for each. The test runs your program as its user would, through the command line
or HTTP, and checks what the Then says. For a spec named `answer` in a Go project, the test above is a Go test in
`acceptance/answer/`.
```

Label: Fail - agreed. "for each scenario" and the clarity jumps. Concision hurting.

## 24. doc: odh/CLAUDE.md:8

Use: test
Piece: [`README.md`](README.md) maps
Verdict: pass

```text
# odh

- [`README.md`](README.md) maps the system, and its Terms table defines odh's words. Read it before work that
  crosses packages or modules. Change the README in the same commit as code that makes one of its sentences false.
```

Label (Claude): Pass

## 25. doc: odh/CLAUDE.md:3

Use: test
Piece: You are the owner
Verdict: pass

```text
# odh

You are the owner and long-term maintainer of this codebase, and its design is up to you.
```

Label (Claude): Pass

## 26. doc: odh/uat/README.md:51

Use: test
Piece: A folder named for a spec
Verdict: fail

```text
## When a test belongs here

- A folder named for a spec holds that spec's tests until the spec is accepted. They are then folded into the
  lasting files, and the folder is deleted.
```

Label (Claude): Fail - "folded into the lasting files" names files by a made-up phrase. Say which files:
uat/testdata/<feature>/.

## 27. doc: odh/docs/practices.md:62

Use: test
Piece: Who may send which command
Verdict: pass

```text
### Commands

- Who may send which command is checked where the request enters odh. The model checks only the entity's state, such
  as whether an order is placed.
```

Label: Pass - a little awkward, but legible.

## 28. doc: practices/guide.md:8

Use: test
Piece: Keep the code small
Verdict: pass

```text
## Principles

- Keep the code small and simple. Measure small in lines. Simple is not the same as easy.
```

Label (Claude): Pass

## 29. doc: kiln/docs/reference.md:392

Use: test
Piece: A helper a script runs
Verdict: fail

```text
## Monitors

- A helper a script runs goes in a subdirectory, such as `lib/`. kiln refuses any other file directly in the
  monitor's directory. A script finds its own directory as `$(dirname "$0")`, and the monitor's name as that
  directory's.
```

Label (Claude): Fail - "and the monitor's name as that directory's" leaves out the words the reader needs. Plain: the
monitor's name is the name of that directory.

## 30. doc: odh/.claude/skills/sandbox/SKILL.md:39

Use: test
Piece: Place the sandbox in
Verdict: fail

```text
## 1. Choose what it shows

- Place the sandbox in `order`, in [`tools/sandbox/main.go`](../../../tools/sandbox/main.go), after the pages whose
  words it uses. The home page lists the sandboxes in that order, journeys apart from mechanisms, and each page's
  last summary links to the next.
  `TestOrder` fails until `order` names the new sandbox.
```

Label (Claude): Fail - "Place the sandbox in order", where order is a variable, reads as the order module. "after the
pages whose words it uses" and "journeys apart from mechanisms" are riddles.

## 31. shown: practices-health-style.txt:3

Use: test
Piece: Total has a condition
Verdict: fail

State: A developer ran `go tool health .` and then `go tool style -l .` in a module whose file order/order.go breaks
four rules.

```text
order/order.go:15: Total has a condition with 2 of && and ||
```

Label (Claude): Fail - "a condition with 2 of && and ||" is garbled, and gives no fix.

## 32. shown: practices-health-style.txt:4

Use: test
Piece: 8  order/order.go
Verdict: fail

State: A developer ran `go tool health .` and then `go tool style -l .` in a module whose file order/order.go breaks
four rules.

```text
 8  order/order.go
```

Label (Claude): Fail - a bare 8 with no word saying it is a score, out of 10, or whether 8 is good.

## 33. shown: practices-health-style.txt:8

Use: test
Piece: a blank line follows a closing brace
Verdict: fail

State: A developer ran `go tool health .` and then `go tool style -l .` in a module whose file order/order.go breaks
four rules.

```text
order/order.go:15: a blank line follows a closing brace
```

Label (Claude): Fail - reads as a fact about the file, not a rule it breaks. You already rewrote it: "the line breaks
this rule: a blank line follows a closing brace".

## 34. shown: kiln-refusals.txt:2

Use: skip
Piece: kiln queue: refused
Verdict: skip

State: A developer ran three kiln commands in a repository that kiln refused or did not know.

```text
kiln queue: refused: kiln builds on the branch main, which this repository lacks: commit to main, or run git branch -m main
```

Label: Out of scope - a wrapped Go error shown to a kiln user, a larger kiln question.

## 35. shown: kiln-refusals.txt:5

Use: test
Piece: kiln: unknown command bogus
Verdict: fail

State: A developer ran three kiln commands in a repository that kiln refused or did not know.

```text
kiln: unknown command bogus
```

Label (Claude): Fail - no next step, such as "run kiln help".

## 36. shown: kiln-help.txt:10

Use: test
Piece: kiln accept <name>
Verdict: fail

State: A developer ran `kiln help`.

```text
  kiln accept <name>       take the work: retire the spec, or land its amendments first; or land a waiting fix
```

Label (Claude): Fail - "take the work: retire the spec, or land its amendments first; or land a waiting fix". "Take the
work" is vague, and the or/first/or chain hides what the command does in which case.

## 37. shown: kiln-help.txt:28

Use: test
Piece: kiln monitor show <name>
Verdict: fail

State: A developer ran `kiln help`.

```text
  kiln monitor show <name> show how a monitor's last run ended, then wait for return
```

Label (Claude): Fail - "then wait for return" reads as waiting for something to come back. It means: press Return to
exit.

## 38. shown: odh-refusals.txt:2

Use: test
Piece: That is no longer on the menu
Verdict: pass

State: Each line is the one message a diner sees on the page after odh refused what they asked. The lines are separate
states.

```text
That is no longer on the menu.
```

Label (Claude): Pass

## 39. shown: odh-refusals.txt:5

Use: test
Piece: We could not find that page
Verdict: pass

State: Each line is the one message a diner sees on the page after odh refused what they asked. The lines are separate
states.

```text
We could not find that page.
```

Label (Claude): Pass

## 40. shown: odh-refusals.txt:8

Use: test
Piece: This order takes no more changes
Verdict: fail

State: Each line is the one message a diner sees on the page after odh refused what they asked. The lines are separate
states.

```text
This order takes no more changes.
```

Label: Fail - agreed, it could be said more plainly.

## 41. comment: odh/modules/menu/internal/model/stock.go:140

Use: example
Piece: PauseCmd is the port
Verdict: fail

```go
// ClosesQuery asks when the range of hours that is open now closes. The zero time means the restaurant is outside
// its hours now.
type ClosesQuery struct {
	menu.Ref
}

// PauseCmd is the port's command with a Queryer for the menu. Pause queries Closes for the time at which the range that
// is open now closes.
type PauseCmd struct {
	menu.PauseCmd
	Closes aggregate.Queryer[ClosesQuery, time.Time]
}
```

Label: Fail: "Pause queries Closes for the time at which the range that is open now closes." That's terrible. Contrast
it with menu.go's "PauseCmd pauses new orders for as long as For says, from now", which says what the command does.

## 42. comment: odh/modules/menu/menu.go:339

Use: example
Piece: PauseCmd pauses new orders
Verdict: pass

```go
// PauseCmd pauses new orders for as long as For says, from now.
type PauseCmd struct {
	Ref
	For Pause `json:"for"`
}
```

Label: Pass: it's clear what the command does. It pauses new orders.

## 43. comment: odh/modules/menu/internal/model/stock.go:147

Use: test
Piece: Pause stops new orders
Verdict: fail

```go
// Pause stops new orders from now until the pause's end. A pause to the close queries the menu for that time, and fails
// while the restaurant is closed. Pausing again sets a new end, even an earlier one. The port refuses a cmd.For other
// than the three menu.Pause values. So Pause treats each cmd.For but Pause40Minutes and PauseToClose as Pause20Minutes.
func (s *Stock) Pause(cmd PauseCmd, now time.Time) (Event, error) {
	until := now.Add(20 * time.Minute)
	switch cmd.For {
```

Label (Claude): Fail - "until the pause's end" is circular. "A pause to the close" is a made-up phrase for PauseToClose.
"treats each cmd.For but Pause40Minutes and PauseToClose as Pause20Minutes" is a riddle.

## 44. comment: odh/modules/menu/internal/model/stock.go:13

Use: test
Piece: Stock is what
Verdict: fail

```go
// Stock is what a restaurant's kitchen has sold out. soldOut maps each item's or choice's ID to the time it comes
// back. The zero time means it stays out until restocked. Stock has its own stream, so the many 86s in a shift stay
// out of the menu's stream. pausedUntil is when the latest pause ends, which may have passed.
type Stock struct {
	soldOut     map[uuid.UUID]time.Time
	pausedUntil time.Time
	version     int
}
```

Label (Claude): Fail - "Stock is what a restaurant's kitchen has sold out" is a riddle, and false: Stock also holds the
pause.

## 45. comment: odh/modules/menu/menu.go:870

Use: test
Piece: PauseToClose lasts until
Verdict: fail

```go
const (
	Pause20Minutes Pause = "20m"
	Pause40Minutes Pause = "40m"
	// PauseToClose lasts until the Range that is open now closes.
	PauseToClose Pause = "close"
)
```

Label (Claude): Fail - the same stutter as 41: "the Range that is open now closes". Plain: lasts until the restaurant
closes.

## 46. comment: odh/modules/order/internal/model/model.go:203

Use: test
Piece: AddItemCmd is the port
Verdict: fail

```go
// AddItemCmd is the port's command with a Queryer. AddItem queries Prices for the menu's current price of the line.
type AddItemCmd struct {
	order.AddItemCmd
	Prices aggregate.Queryer[menu.PriceQuery, menu.Prices]
}
```

Label (Claude): Fail - restates the struct ("the port's command with a Queryer"), and never says what AddItem does. "the
menu's current price of the line" is garbled.
