# Fresh labels for the prose agent

These pieces come from odh and kiln. Neither labels.md nor prose.md has seen them, and no change to prose.md may be
tuned on them. Label each as a developer with the code open would: write pass or fail after "Verdict:", and a few
words of why on the Label line if you like. Half were drawn from comments that carry a smell, and half from comments
of 15 or more words, at random. Which half each came from is left out on purpose. Each block shows the whole
declaration, and a short one is followed by lines that use it.

## 1. comment: odh/mcp/cart.go:267

Use: test
Piece: whole reports whether err
Verdict:

```go
// whole reports whether err fails set_cart whole: a refusal of the whole cart, or an error that is no refusal.
func whole(err error) bool {
	return err != nil && (!kit.Final(err) || errors.Is(err, order.ErrTakenOver) || errors.Is(err, order.ErrClosed))
}

odh/mcp/cart.go:162  if _, err := d.RemoveItem(id); whole(err) {
odh/mcp/cart.go:172  if whole(err) {
```

Label: Fail - perhaps if I had more context from the file, but this tells me nothing. even the function name here is
bad. a function name whole which takes and err...

## 2. comment: odh/tools/load/step.go:341

Use: test
Piece: newPoolRecords returns the record
Verdict:

```go
// newPoolRecords returns the record of each pool in n, a node's reading at a step's end, from o, its reading at the
// start. A node that keeps its stores in memory has no pool.
func newPoolRecords(n, o node) map[string]poolRecord {
	records := map[string]poolRecord{}
	for name, p := range n.Postgres {
		was := o.Postgres[name]
		waited, queries := p.Waited-was.Waited, p.Queries.minus(was.Queries)
		records[name] = poolRecord{
			WaitedShare: share(float64(waited), float64(p.Acquires-was.Acquires)),
			MeanWaitMS:  mean(p.WaitSeconds-was.WaitSeconds, waited),
			MeanQueryMS: mean(queries.Seconds, queries.Calls),
			InUse:       p.InUse,
			Max:         p.Max,
		}
	}

	return records
}

odh/tools/load/step.go:599  Pools:          newPoolRecords(n, o),
```

Label: 

## 3. comment: kiln/internal/kiln/fix.go:149

Use: test
Piece: sideOf is what the
Verdict:

```go
// sideOf is what the session at the seat s of f may write.
func (f *fixing) sideOf(s seatName) side {
	own := f.side
	if s == verifySeat {
		own.role = verifyRole
	}

	return own
}

kiln/internal/kiln/build.go:783  side: b.sideOf(codeSeat), tested: rec.Tested, commanded: rec.Commanded}
kiln/internal/kiln/build.go:789  side: b.sideOf(verifySeat)}
kiln/internal/kiln/checkouts.go:195  helpers := b.sideOf(codeSeat).helpers
kiln/internal/kiln/job.go:170  func (b *build) sideOf(s seatName) side {
```

Label:

## 4. comment: odh/internal/aggregate/aggregatetest/aggregatetest.go:49

Use: test
Piece: Reminder is one row
Verdict:

```go
// Reminder is one row of a reminder table. Given events are applied to a new root, and then dueAt must return At.
type Reminder struct {
	Given []any
	At    time.Time
}

odh/internal/aggregate/aggregatetest/aggregatetest.go:56  func Reminders[T aggregate.Root](t *testing.T, newRoot func() T, dueAt func(T) time.Time, rows map[string]Reminder) {
```

Label: This is mostly ok "and then dueAt must return At" is what gives me pause. Maybe the context of the file would
help this make more sense.

## 5. comment: odh/tools/sandbox/outbox/outbox.go:174

Use: test
Piece: A State is the
Verdict:

```go
// A State is the whole sandbox as the page draws it. Gen counts the resets, so the page knows when to start over. Up
// says whether the node runs, and Provider is "", "down", "slow" or "refuse". RetryAfterMs, RetryEveryMs and SlowMs are
// retryAfter, retryEvery and slowAnswer.
type State struct {
	Gen          int       `json:"gen"`
	RetryAfterMs int64     `json:"retryAfterMs"`
	RetryEveryMs int64     `json:"retryEveryMs"`
	SlowMs       int64     `json:"slowMs"`
	Up           bool      `json:"up"`
	Provider     Fault     `json:"provider"`
	Payments     []Payment `json:"payments"`
	Calls        []Call    `json:"calls"`
}

odh/tools/sandbox/outbox/outbox.go:328  func (s *Sandbox) State() State {
odh/tools/sandbox/outbox/outbox.go:330  st := State{Gen: s.gen, RetryAfterMs: retryAfter.Milliseconds(), RetryEveryMs: retryEvery.Milliseconds(),
odh/tools/sandbox/outbox/wasm/main.go:22  "state":  js.FuncOf(func(js.Value, []js.Value) any { return tab.JSON(s.State()) }),
odh/tools/sandbox/outbox/outbox_test.go:42  i := slices.IndexFunc(s.State().Calls, func(c outbox.Call) bool { return c.ID == id })
```

Label: This is fine.

## 6. comment: kiln/internal/tui/tui.go:196

Use: test
Piece: Reading is one gauge's
Verdict:

```go
// Reading is one gauge's reading of a build's landing, or of the whole repository in a monitor's run.
type Reading struct {
	Gauge string
	// At is when kiln wrote it, which orders the readings of one gauge as their landings were.
	At time.Time
	// Value is nil when kiln could not take the reading.
	Value *float64
	// Line is the line it was read against, such as ≥ 80. Crossed is whether it fell on the line's wrong side.
	Line    string
	Crossed bool
}

kiln/internal/tui/theme_test.go:123  Readings: []Reading{{Gauge: "mutation score", At: at(2 * time.Hour), Value: &worst, Line: "≥ 80", Crossed: true}},
kiln/internal/tui/theme_test.go:142  Readings: []Reading{{Gauge: "mutation score", At: at(time.Hour), Value: &best, Line: "≥ 80"}},
kiln/internal/tui/theme_test.go:151  {At: at(4 * time.Minute), Input: "Reading the spec."},
kiln/internal/tui/fits_test.go:102  Readings: []Reading{{Gauge: "mutation score with a long name", At: at, Value: v(70.5), Line: "≥ 80",
```

Label:

## 7. comment: kiln/internal/kiln/kiln.go:1763

Use: test
Piece: acceptFix queues the landing
Verdict:

```go
// acceptFix queues the landing of b's fix, which waits on its branch, and lands it. The commit the developer
// accepted is the commit the audit last read.
func (r *Repo) acceptFix(ctx context.Context, b *build) error {
	tip, err := r.git.Head(ctx, b.tree)
	if err != nil {
		return err
	}

	err = r.store.set(b.rec.Name, func(s *record) {
		s.State, s.Accepted, s.AcceptedAt, s.Audited, s.Accepting = queued, true, tip, tip, 0
		s.Code.Rounds, s.Verify.Rounds = 0, 0
	})
	if err != nil {
		return err
	}

	return r.landAccepted(ctx, b)
}

kiln/internal/kiln/kiln.go:1727  err = r.acceptFix(ctx, b)
```

Label:

## 8. comment: kiln/internal/gittest/contract_test.go:237

Use: test
Piece: replay makes a repository
Verdict:

```go
// replay makes a repository of h's commits and branches, through git fast-import, and answers its git. It fails t
// where git names a branch's commit otherwise than h does.
func replay(t *testing.T, h *History) *git.Git {
	repo := t.TempDir()
	h.mu.Lock()
	defer h.mu.Unlock()
	cmd := exec.Command("/bin/sh", "-c", `git init --quiet -b main && git fast-import --quiet`)
	cmd.Dir, cmd.Stdin = repo, strings.NewReader(h.stream())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git fast-import: %v\n%s", err, out)
	}

	g, err := git.New(repo, os.Environ())
	if err != nil {
		t.Fatal(err)
	}

	for branch, tip := range h.mu.branches {
		if got, err := g.Tip(t.Context(), branch); err != nil || got != tip {
			t.Fatalf("git names %s's commit %s (%v); the stand-in names it %s", branch, got, err, tip)
		}
	}

	return g
}
```

Label:

## 9. comment: odh/modules/menu/bounds_test.go:45

Use: test
Piece: TestNameBounds checks that each
Verdict:

```go
// TestNameBounds checks that each command refuses a name of more than menu.MaxName runes, or a rune outside the
// default characters. It checks that a name may hold a joiner between two other characters. The refusal of 121
// runes names the bound, 120.
func TestNameBounds(t *testing.T) {
	refused := map[string]string{
		"of 121 characters":                     strings.Repeat("é", 121),
		"with a line break":                     "Bur\nger",
		"with a tab":                            "Bur\tger",
		"with NUL":                              "Bur\x00ger",
		"with an escape":                        "Bur\x1b[31mger",
		"with a zero-width space, U+200B":       "Bur\u200bger",
		"with a right-to-left override, U+202E": "Bur\u202eger",
		"with a line separator, U+2028":         "Bur\u2028ger",
		"of a lone joiner, U+200D":              "\u200d",
	}
	taken := map[string]string{
		"of 120 characters":                  strings.Repeat("é", 120),
		"in Persian, with U+200C":            "می\u200cخانه",
		"with an emoji joined by U+200D":     "Chef 👩\u200d🍳",
		"with spaces that the command trims": "  Burger ",
	}

	kittest.Run(t, nodes, func(t *testing.T, menus menu.Port) {
		ctx, ref := t.Context(), menu.Ref{RestaurantID: uuid.NewV7()}
		for whose, do := range namers {
			for what, name := range refused {
				refuses(t, whose+" name "+what, do(ctx, menus, ref, name), "")
			}

			for what, name := range taken {
				takes(t, whose+" name "+what, do(ctx, menus, ref, name))
			}

			refuses(t, whose+" name of 121 letters", do(ctx, menus, ref, strings.Repeat("a", 121)), "120")
		}
	})
}
```

Label:

## 10. comment: kiln/internal/kiln/tend.go:260

Use: test
Piece: stands is what kiln
Verdict:

```go
// stands is what kiln tend reads to learn where names stand. It reads the monitors at main's tip and the ledger at
// most once, however many names it judges, since a shell's completion judges every name.
type stands struct {
	book book
	// monitors reads the monitors at main's tip at its first call, as readMonitorsAt says.
	monitors func() (monitorsAt, error)
}

kiln/internal/kiln/tend.go:269  func (r *Repo) readStands(ctx context.Context) (stands, error) {
kiln/internal/kiln/tend.go:271  return stands{book: k, monitors: sync.OnceValues(func() (monitorsAt, error) { return r.readMonitorsAt(ctx) })}, err
kiln/internal/kiln/tend.go:276  func (s stands) of(name Spec) (tending, error) {
kiln/internal/kiln/work.go:222  if stands, err := b.proof(ctx, head); err != nil || !stands {
```

Label:

## 11. comment: kiln/internal/tui/tui_test.go:1064

Use: test
Piece: TestKeyLists holds that ?
Verdict:

```go
// TestKeyLists holds that ? on each screen of a build lists every key that screen takes, over the screen. Esc closes
// the list, and the screen shows again. Home's footer names its keys.
func TestKeyLists(t *testing.T) {
	now := time.Now()
	call := claude.Action{At: now, Tool: "Bash", Input: `cp -R "$WORK/_given/right/." .`, Took: 50 * time.Millisecond}
	b := &Build{Spec: "x", Approved: "0123456789abcdef", Size: 1, Started: now, Outcome: "landed", Ended: Landed,
		Steps: []Step{&Run{Role: "build", Session: "s", Why: "first run", Start: now, End: now.Add(time.Second)},
			&Gate{Start: now, End: now.Add(time.Second), Passed: true},
			&Run{Role: "audit", Session: "a", Why: "audit, try 1", Start: now, End: now.Add(time.Second)},
			&Gate{Start: now, End: now.Add(2 * time.Second), Passed: true, Landing: true}}}
	src := source{specs: []Spec{{Name: "x", State: Landed, Builds: []*Build{b}}},
		calls: map[string]claude.Recounted{"s": {Answer: "Built x.", Actions: []claude.Action{call}}},
		text: "# Spec 1: x\n\n## Overview\n\nX answers.\n\n## Acceptance tests\n\n### 1. X answers\n\n" +
			"- **Given**: nothing.\n- **When**: X is called.\n"}
	scrolls := []string{"j ↓", "k ↑", "f space pgdn", "b pgup", "d ctrl+d", "u ctrl+u", "h ←", "l →", "g home",
		"G end"}
	m := drive(t, src, "", sized(120, 30))
	if foot := footOf(m); !regexp.MustCompile(`^ j/k select · tab panel · / filter · enter open · ` +
		`s spec as approved · \? keys · q quit *$`).MatchString(foot) {
		t.Errorf("home's footer is %q", foot)
	}

	// Each screen opens from the one before, by the keys open. row is a row of it that the key list covers.
	for _, tc := range []struct {
		name string
		open []tea.Msg
		row  string
		// keys are the rows of the key list, each a binding's keys. lacks is a row it must not hold.
		keys  []string
		lacks string
	}{
		{"home", nil, `(?m) x +✓ landed +1 test `,
			[]string{"j ↓", "k ↑", "tab", "shift+tab", "/", "enter", "s", "esc", "?", "q ctrl+c"}, ""},
		{"a build", []tea.Msg{press('j'), press(tea.KeyEnter)}, `(?m)^ +gate +✓ passed · landing +\d+[sm] *$`,
			[]string{"j ↓", "k ↑", "space pgdn", "b pgup", "g home", "G end", "enter", "s", "esc", "?", "q ctrl+c"},
			""},
		{"a run", []tea.Msg{press(tea.KeyEnter)}, `(?m)^  \d\d:\d\d:\d\d Bash +cp -R .* +\d+\.\ds *$`,
			append(slices.Clone(scrolls), "s", "esc", "?", "q ctrl+c"), ""},
		{"the spec text", []tea.Msg{press('s')}, `(?m)^- \*\*Given\*\*: nothing\. *$`,
			append(slices.Clone(scrolls), "esc", "?", "q ctrl+c"), "│ s  "},
	} {
		m = sendAll(m, tc.open...)
		shows(t, m, tc.row)
		m = sendAll(m, tea.KeyPressMsg{Code: '?', Text: "?"})
		listed := screenOf(m)
		if !regexp.MustCompile(`│ keys +│`).MatchString(listed) {
			t.Errorf("%s: the key list has no title keys:\n%s", tc.name, listed)
		}

		for _, k := range tc.keys {
			if !strings.Contains(listed, "│ "+k+"  ") {
				t.Errorf("%s: the key list names no %q:\n%s", tc.name, k, listed)
			}
		}

		switch {
		case tc.lacks != "" && strings.Contains(listed, tc.lacks),
			regexp.MustCompile(tc.row).MatchString(listed):
			t.Errorf("%s: the key list holds %q, or does not cover %s:\n%s", tc.name, tc.lacks, tc.row, listed)
		}

		if m = sendAll(m, press(tea.KeyEscape)); strings.Contains(screenOf(m), "│ keys ") {
			t.Errorf("%s: esc left the key list open:\n%s", tc.name, screenOf(m))
		}

		shows(t, m, tc.row)
	}

	shows(t, m, `(?m)^x · as approved at 0123456789ab *$`)
}
```

Label:

## 12. comment: odh/node/ports_bench_test.go:279

Use: test
Piece: BenchmarkPayload encodes and decodes
Verdict:

```go
// BenchmarkPayload encodes and decodes the three values that cross between nodes most. They are the reference menu,
// a cart of four lines, and an order placed from such a cart. odh encodes each as kit's handler replies to a call, and
// decodes each as kit's client reads that reply. So it runs kit's own options, and cannot drift from them. The floor
// does the same with net/http and encoding/json/v2's defaults. Neither opens a connection. A reply goes to a writer
// that drops it, and a client reads the reply's bytes from a RoundTripper that holds them.
func BenchmarkPayload(b *testing.B) {
	edge, p := benchNode(b, "local")
	restaurant, item := benchRestaurant(b, p)
	cart := (&benchBrowser{edge: edge, cookies: map[string]string{}}).fill(b, p, restaurant, item)
	placed := (&benchBrowser{edge: edge, cookies: map[string]string{}}).placed(b, p, restaurant, item)
	m, errMenu := p.menus.Get(b.Context(), menu.GetQuery{RestaurantID: restaurant})
	c, errCart := p.orders.Get(b.Context(), order.GetQuery{OrderID: cart})
	o, errOrder := p.orders.Get(b.Context(), order.GetQuery{OrderID: placed})
	for _, err := range []error{errMenu, errCart, errOrder} {
		if err != nil {
			b.Fatal(err)
		}
	}

	payload(b, "menu", m)
	payload(b, "cart", c)
	payload(b, "order", o)
}
```

Label:

## 13. comment: odh/modules/order/service/service.go:130

Use: test
Piece: Sale is what the
Verdict:

```go
// Sale is what the tax engine taxes. From is the restaurant, and To is where the diner gets the order. Items is the
// cost of the items, and Fees are the fees on them.
type Sale = model.Sale

odh/modules/order/service/service.go:114  Calculate(ctx context.Context, sale Sale) ([]order.Tax, error)
odh/modules/order/service/service.go:186  sale := Sale{From: from, To: to, Channel: o.Channel, Items: q.Subtotal, Fees: q.Fees}
odh/modules/order/service/fake.go:14  func (FakeTaxes) Calculate(_ context.Context, sale Sale) ([]order.Tax, error) {
```

Label:

## 14. comment: kiln/internal/kiln/config.go:70

Use: test
Piece: AcceptanceTests is the path
Verdict:

```go
type config struct {
	...
	AllowedHosts []string `json:"allowedHosts,omitempty"`
	// AllowUnixSockets lets a session's shell commands connect to and listen on any Unix socket, when true. Set it
	// for a tool that opens a Unix socket, such as GoLand, which opens one as it starts. A Unix socket can reach a
	// local service outside Claude Code's sandbox, such as Docker. Absent or false, the sandbox refuses each Unix
	// socket.
	AllowUnixSockets bool `json:"allowUnixSockets,omitempty"`
	// WritablePathCommands lists shell commands that print paths, such as ["go env GOCACHE GOMODCACHE"]. A
	// session's shell commands may write to each printed path, as well as to the session's checkout and $TMPDIR.
	// Claude Code's sandbox still refuses a write under a printed path to some files that run code, such as a git
	// hook or .zshrc. kiln runs each listed command with sh -c. kiln reads each word that the command prints as one
	// absolute path. No session starts while a listed command fails, or prints a path that is not absolute. A
	// printed path that holds the checkout, kiln's cache or the home directory, even by a link, stops a session
	// too. Absent, kiln adds no path to those that Claude Code's sandbox allows on its own.
	WritablePathCommands []string `json:"writablePathCommands,omitempty"`
	// MCPServers lists the only MCP servers a session may call, by name, such as {"docs": {"command": "docs-mcp"}}.
	// Write each server as Claude Code's own mcpServers setting holds one. Each server runs outside the sandbox that
	// confines a session's shell commands. Absent, a session calls no MCP server.
	MCPServers map[string]json.RawMessage `json:"mcpServers,omitempty"`
	// Workflow is how kiln builds a spec: "build", "build-and-verify" or "verify-first". Absent or "build", one build
	// session writes the code and the acceptance tests. Otherwise, a verify session writes the acceptance tests from
	// the spec alone, and a build session writes the code. kiln proves the tests fail on main before the build session
	// reads them. "build-and-verify" starts both sessions at once. "verify-first" starts the build session once the
	// tests are proved. The verify session never reads the build session's work. A build uses the value that main held
	// when the build was queued.
	Workflow workflow `json:"workflow,omitempty"`
	// AcceptanceTests is the path that holds a spec's acceptance tests, such as "uat/{spec}/". kiln puts the spec's
	// name in place of {spec}. A list of such paths gives each spec several paths. Each path holds some text before
	// {spec}. No listed path's text before {spec} starts with another's. kiln queue refuses every spec while
	// acceptanceTests is absent. A build uses the value that main held when the build was queued.
	AcceptanceTests paths `json:"acceptanceTests,omitempty"`
	// TestHelpers lists paths of helper code that the acceptance tests call, such as ["internal/testutil/"]. A verify
	// session may write these paths, besides the acceptance tests and the spec's amendment file. The build session
	// may write these paths too. kiln queue refuses a spec whose acceptance path equals, holds or lies under one of
	// these paths. A build uses the value that main held when the build was queued.
	TestHelpers []string `json:"testHelpers,omitempty"`
	// TestFiles lists patterns that name the project's test files, such as ["*_test.go", "testdata"]. A file is a test
	// file when a pattern matches an element of its path, by Go's path.Match. A pattern holds no slash. In a monitor
	// whose workflow is "build-and-verify" or "verify-first", the files under testHelpers are test files too. So are
	// the files under each acceptanceTests path's part before {spec}. Such a monitor's verify session writes only test
	// files, and its fix session writes none. Absent, kiln refuses each such monitor.
	TestFiles []string `json:"testFiles,omitempty"`
	// Reaudit lists paths whose changes the audit must read before the work lands, such as ["migrations/"]. The
	// first audit reads the whole work. The work may change one of these paths after an audit read it. A later audit
	// then reads that change alone. Each later audit spends a round of the session that writes the code. Past rounds,
	// the build stops. Absent, the audit never reads what a session changes in answer to the audit's findings.
	Reaudit []string `json:"reaudit,omitempty"`
	// Notify is a command that receives each notification, such as ".kiln/notify". A notification says that a build
	// or a fix needs the developer. The command runs with sh -c, and reads the notification as JSON from the
	// environment variable KILN_NOTICE. kiln kills a command that runs past 30 seconds. Absent, or when the command
	// fails, kiln prints the notification as an OSC 9 escape sequence. A terminal shows that sequence as a desktop
	// notification.
	Notify string `json:"notify,omitempty"`
	// Timeout is how long one command that kiln runs for the project may take, such as one gate command. It is also
	// how long a session may print nothing. Past it, kiln kills that command or session. It does not limit a whole
	// build. Write a Go duration above zero, such as "2h". Absent, it is 1 hour.
	Timeout timeout `json:"timeout,omitempty"`
}
```

Label:

## 15. comment: odh/tools/load/report.go:160

Use: test
Piece: peak is what the
Verdict:

```go
// peak is what the sampler saw in one step. held is the most memory the tool held, and open the most connections. lags
// holds each subscription that lagged a second or more.
type peak struct {
	held uint64
	open int64
	lags map[string]lag
}

odh/tools/load/report.go:157  peak   peak
odh/tools/load/report.go:231  s.peak.held = max(s.peak.held, held)
odh/tools/load/report.go:232  s.peak.open = max(s.peak.open, open)
odh/tools/load/report.go:238  if s.peak.lags == nil {
```

Label:

## 16. comment: kiln/internal/kiln/monitor.go:74

Use: test
Piece: Windows are the hours
Verdict:

```go
type settings struct {
	// Each field's doc is the hover an editor shows for its key, as TestSchema builds it. So each stands alone.

	// Schema is the path of the JSON Schema that an editor checks this file against:
	// "../../generated/monitor.schema.json". kiln init writes that schema to .kiln/generated/. kiln ignores this key.
	Schema string `json:"$schema,omitempty"`
	// Hours is the number of whole hours between runs of the monitor, from 0 to 65535, such as 1. With 0, every
	// kiln monitor run runs the monitor. Absent, it is 24.
	Hours uint16 `json:"hours"`
	// Windows are the hours of the day in which a run of the monitor may start, such as ["22-6"]. Each is
	// "<from>-<to>", two different whole hours from 0 to 23, in the machine's time zone. A window opens at the start
	// of hour <from>, and closes at the start of hour <to>. "22-6" runs from 10 pm past midnight to 6 am. A run that
	// started goes on after its window closes. Absent, the monitor may start at any time. kiln refuses an empty list.
	Windows []string `json:"windows"`
	// Recheck says whether the gate of the monitor's fix runs the monitor's check or gauge again. Absent or true, the
	// gate runs it, and fails while it still finds the problem. Set it false when no fix clears the problem until the
	// fix is deployed. kiln refuses recheck in a monitor with no command and no agent.md.
	Recheck *bool `json:"recheck"`
	// MustAccept, when true, keeps each fix that passes on its branch until the developer runs kiln accept on it.
	// Absent or false, a fix that passes lands on main. kiln refuses mustAccept in a monitor with no command and no
	// agent.md.
	MustAccept bool `json:"mustAccept"`
	// WritesTests, when true, lets a fix write the acceptance tests of every spec. Those are the files under the
	// part of each acceptance path before {spec}, such as uat/ for "uat/{spec}/". Absent or false, a fix writes
	// nothing there. kiln then refuses the monitor while kiln.json's acceptanceTests is absent, or names a path that
	// starts with {spec}. kiln refuses writesTests in a monitor with no command and no agent.md.
	WritesTests bool `json:"writesTests"`
	// Workflow is how kiln runs the monitor's fix: "build", "build-and-verify" or "verify-first". Absent or "build",
	// one session of agent.md writes the fix and any test of it. Otherwise, a verify session of verify.md writes tests
	// from the check's finding alone. That session writes only test files, which kiln.json's testFiles names. A
	// session of agent.md writes the fix, and no test file. The agent.md session reads the tests once the gate fails
	// on them alone. "build-and-verify" starts both sessions at once, and "verify-first" starts the fix session once
	// the tests are proved. kiln refuses either in a monitor that lacks a check, verify.md or agent.md, or holds a
	// command, or names writesTests. kiln refuses either while kiln.json names no testFiles. kiln refuses verify.md in
	// a monitor with the workflow "build".
	Workflow workflow `json:"workflow"`
	// AtLeast is the lowest reading of the monitor's gauge that needs no fix, such as 80. A reading below it starts
	// a fix. In a monitor with no command and no agent.md, such a reading notifies the developer instead. A monitor
	// with a gauge names atLeast or atMost, never both. kiln refuses atLeast in a monitor with no gauge.
	AtLeast *float64 `json:"atLeast"`
	// AtMost is the highest reading of the monitor's gauge that needs no fix, such as 0. A reading above it starts a
	// fix. In a monitor with no command and no agent.md, such a reading notifies the developer instead. A monitor
	// with a gauge names atLeast or atMost, never both. kiln refuses atMost in a monitor with no gauge.
	AtMost *float64 `json:"atMost"`
}
```

Label:

## 17. comment: odh/tools/load/main_test.go:389

Use: test
Piece: TestCountsAPanicAsAFailedVisit runs a visit
Verdict:

```go
// TestCountsAPanicAsAFailedVisit runs a visit that panics. The run goes on, and the visit counts as one failed visit,
// under a class of its own. The test runs alone, since the counts of visits are the whole process's.
func TestCountsAPanicAsAFailedVisit(t *testing.T) {
	started, failed := visits.started.Load(), visits.failed.Load()
	end(func() error { panic("the menu is empty") })
	if visits.started.Load()-started != 1 || visits.failed.Load()-failed != 1 {
		t.Errorf("a visit that panicked counted %d started and %d failed; want 1 and 1",
			visits.started.Load()-started, visits.failed.Load()-failed)
	}

	if _, ok := failures.Load("a visit panicked: the menu is empty"); !ok {
		t.Error("the panic's class has no count")
	}

	capture.Text(t, "the class of a visit that panicked", "a visit panicked: the menu is empty")
}
```

Label:

## 18. comment: kiln/internal/kiln/guard.go:37

Use: test
Piece: side is what one
Verdict:

```go
type guard struct {
	spec  Spec
	place git.Worktree
	// head is the commit kiln made at place, or "" for the gate to read there.
	head git.Rev
	// tested is the commit of the verify session's proved tests, or "". The code session holds each file the verify
	// session alone writes as main does, with tested's change applied.
	tested git.Rev
	// allowed holds paths that guarded passes, though it would refuse them otherwise. They are the spec's own files, in
	// the landing that retires the spec.
	allowed []string
	// relinked holds each other spec's file that retire changed and the work did not, by path, with the text retire
	// wrote. The gate takes such a file only as relinked holds it. prepare sets it only for a landing that retires a
	// spec.
	relinked map[string][]byte
	// accepted is kiln's commit that folded an accepted spec's amendments, or "". The build then writes nothing under
	// .kiln/. The gate takes the spec's files only as accepted holds them, with main's changes merged.
	accepted git.Rev
	// commanded is the commit of the work the monitor's command left, or "". The gate passes each path commandWrites
	// names only as commanded holds it.
	commanded git.Rev
	// side is what one session may write, or the zero side where the build has one session.
	side side
}
```

Label:

## 19. comment: kiln/arch_test.go:20

Use: test
Piece: TestArchitecture keeps kiln's layers
Verdict:

```go
// TestArchitecture keeps kiln's layers apart. It checks these rules:
//   - Nothing imports cmd or uat.
//   - Only internal/proc imports os/exec, but for tests, a package whose name ends in test, and tools/. So each
//     program kiln runs obeys proc's one policy.
func TestArchitecture(t *testing.T) {
	format := `{{.ImportPath}} {{join .Imports " "}}|{{join .TestImports " "}} {{join .XTestImports " "}}`
	cmd := exec.Command("go", "list", "-f", format, "./...")
	cmd.Stderr = t.Output()
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}

	for line := range strings.Lines(string(out)) {
		code, tests, _ := strings.Cut(strings.TrimSpace(line), "|")
		pkg, imports, _ := strings.Cut(code, " ")
		for imp := range strings.FieldsSeq(imports) {
			if why := violation(pkg, imp, false); why != "" {
				t.Errorf("%s imports %s: %s", pkg, imp, why)
			}
		}

		for imp := range strings.FieldsSeq(tests) {
			if why := violation(pkg, imp, true); why != "" {
				t.Errorf("%s's tests import %s: %s", pkg, imp, why)
			}
		}
	}
}
```

Label:

## 20. comment: odh/internal/kit/panic.go:10

Use: test
Piece: Recovered logs p to
Verdict:

```go
// Recovered logs p to log, and returns an error that holds p. p is the value that recover returned in a deferred func:
//
//	defer func() {
//		if p := recover(); p != nil {
//			err = kit.Recovered(ctx, log, p, "stream", id)
//		}
//	}()
//
// Recovered logs one line at error level, with the message "panic". The line holds attrs, then "panic", set to p, and
// "stack". The deferred func runs before the panic unwinds, so the stack names the line that panicked.
//
// The error holds no stack, and it is not a *[Error]. So [Final] returns false for it. [Redact] turns it into a 500
// that says only "internal error". Recovered logs where the panic happened, since an error that carried the stack
// could lose it on the way to a log.
func Recovered(ctx context.Context, log *slog.Logger, p any, attrs ...any) error {
	log.ErrorContext(ctx, "panic", append(attrs, "panic", p, "stack", string(debug.Stack()))...)
	return fmt.Errorf("panic: %v", p)
}

odh/internal/kit/edge.go:79  _ = Recovered(r.Context(), e.log, p, "route", cmp.Or(r.Pattern, "none"))
odh/internal/kit/kit.go:887  err = Recovered(ctx, log, p, "route", route, "key", req.Key())
```

Label:

## 21. comment: odh/internal/eventstore/postgres/postgres_bench_test.go:163

Use: test
Piece: itemAdded returns the record
Verdict:

```go
// itemAdded returns the record of the event that adds the reference menu's item number i, which is about the size of
// the menu's other events.
func itemAdded(i int) eventstore.Record {
	data := fmt.Sprintf(`{"item_id":%q,"name":"A menu item named %02d","price":%d}`, uuid.NewV7(), i, 900+i*10)
	return eventstore.Record{Type: "ItemAdded", Data: []byte(data)}
}

odh/internal/eventstore/postgres/postgres_bench_test.go:42  r := itemAdded(0)
odh/internal/eventstore/postgres/postgres_bench_test.go:86  w := eventstore.Write{Stream: stream, Expected: i, Record: itemAdded(i)}
```

Label:

## 22. comment: kiln/internal/kiln/rules_test.go:1233

Use: test
Piece: commanded is what a
Verdict:

```go
// commanded is what a command left of the spec x. It holds x's state, as a row's then words it, its error and
// its drops.
type commanded struct {
	then, err     string
	drop, dropped bool
}

kiln/internal/kiln/rules_test.go:353  commanded := git.Rev(shell(t, repo, "git rev-parse kiln/m"))
kiln/internal/kiln/rules_test.go:386  from, main := string(commanded), "main"
kiln/internal/kiln/rules_test.go:388  from, main = tc.onto+" && git cherry-pick --no-commit "+string(commanded), tc.onto
kiln/internal/kiln/rules_test.go:393  g := guard{spec: "m", place: git.Worktree(repo), commanded: commanded,
```

Label:

## 23. comment: odh/internal/kit/tls.go:23

Use: test
Piece: Cert is the path
Verdict:

```go
type TLSFiles struct {
	// Cert is the path of the file that holds the node's certificate, then each certificate that links it to an
	// authority in CA.
	Cert string
	// Key is the path of the file that holds the certificate's private key.
	Key string
	// CA is the path of the file that holds each authority that the node trusts.
	CA string
}

odh/internal/kit/tls_test.go:138  for name, files := range map[string]kit.TLSFiles{
odh/internal/kit/tls_test.go:151  tls, err := kit.NewTLS(t.Context(), slog.New(slog.DiscardHandler), kit.TLSFiles{}, time.Now)
odh/internal/kit/tls_test.go:348  func serve(t *testing.T, log *lines, files kit.TLSFiles, now func() time.Time) string {
odh/internal/kit/tls_test.go:366  func sharded(t *testing.T, files kit.TLSFiles, now func() time.Time, self string) Port {
```

Label:

## 24. comment: kiln/internal/gittest/gittest.go:78

Use: test
Piece: CommitFiles makes a commit
Verdict:

```go
// CommitFiles makes a commit on branch's tip that writes each of files, and moves branch to it. A branch that is not
// there gets its first commit. CommitFiles answers the commit.
func (h *History) CommitFiles(branch git.Branch, files Files) git.Rev {
	h.t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	tip := h.mu.branches[branch]
	held := maps.Clone(h.mu.commits[tip].files)
	if held == nil {
		held = map[string]blob{}
	}

	for p, content := range files {
		held[p] = blob{content: content, mode: regular}
	}

	return h.commit(branch, commit{parent: tip, files: held})
}

kiln/internal/gittest/contract_test.go:187  g.first = h.CommitFiles("main", Files{"f": "one\n", "dir/g": "in\n", "dir/sub/h": "deep\n", "with space": "a\nb",
kiln/internal/gittest/contract_test.go:191  g.side = h.CommitFiles("side", Files{"s": "side\n"})
kiln/internal/gittest/contract_test.go:192  g.second = h.CommitFiles("main", Files{"f": "two\n", "dir/sub/h": "deeper\n", "new/n": "n\n"})
kiln/internal/gittest/contract_test.go:193  g.orphan = h.CommitFiles("orphan", Files{"o": "o\n"})
```

Label:
