# repotest.Shown calls the capture of a live subtest stale

Found 2026-12-23, by odh while it took v0.14.0.

## What happens

`repotest.Shown` tells the developer to delete a capture that a test still writes. In odh it names nine. The test hands
its `t` to a helper in another package, and the helper starts the subtests:

```go
func TestMove(t *testing.T) {
	kit.Run(t, "a node", func(t *testing.T) { capture.Text(t, "a refusal", "Hi") })
}
```

`Stale`, in `internal/prose`, reads the Go files of the test's own package and guesses which subtests exist. No string
there gives the name `over-http`, which `kit.Run` passes to `t.Run`.

The source cannot settle which subtests run, so a better guess would still be wrong somewhere. The guess also finds
little: in kiln, one stale capture planted beside the live ones in each of 24 directories gave no report.

## What should happen

- `Shown` and `Stale` judge a capture by its top-level test alone. They report `TestGone.txtar` and
  `TestGone/a_case.txtar` when the package declares no `TestGone`.
- They report no capture of a subtest while its top-level test exists, whatever the subtest's name.
- The code that guesses the names of subtests is gone: `internal/prose/subtests.go`, and its use in `Stale`.
- The docs of `Shown`, of `Stale` and of package `prose` say that a deleted subtest's capture is not reported. They tell
  the developer to delete that file by hand, since its messages still count as shown.

This takes back what commit d14f7d5 added. These tests hold the old behavior, and change with it:

- `TestShownGoneSubtest` and `TestShownKeepsFlags` in `repotest/repotest_test.go`, with the capture
  `repotest/testdata/shown/TestShownGoneSubtest.txtar`
- `TestStaleDoc` in `internal/prose/prose_test.go`

The report of a deleted subtest is out of scope. A design that would find one: after a full run of a package passes,
`capture` deletes each capture of a subtest that the run did not write. It needs a call in each package's `TestMain`.
It waits until a stale capture is shown to do harm.

A run of one subtest still deletes no other capture, and `Shown` still starts no test.

## How to see it

Give `Stale` a module with these three files. It returns the capture, and should return nothing:

```text
kit/kit.go                                     func Run(t *testing.T, node string, f func(*testing.T)) { t.Run("over-http", f) }
menu/menu_test.go                              func TestMove(t *testing.T) { kit.Run(t, "a node", func(t *testing.T) {}) }
menu/testdata/shown/TestMove/over-http.txtar   any text
```
