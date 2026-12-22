# repotest.Shown counts the capture of a subtest that is gone

Found 2026-12-22, by the readers of the rework of package `internal/prose`.

## What happens

A user renames or deletes a subtest that saves a capture. The old file stays under `testdata/shown`, and
`repotest.Shown` passes. A message that only the old file holds still counts as shown, though no test shows it any more.

In `internal/prose/capture.go`, `Stale` compares only the part of the path before the first `/` with the tests of the
package. So it misses `TestCommand/gone.txtar` while `TestCommand` exists.

## What should happen

- `repotest.Shown` fails on the capture of a subtest that no longer runs, and names the file, as it does for a test.
- A run of one test, such as `go test -run TestCommand/one`, deletes and reports no capture of another subtest.
- The doc of `Stale` no longer tells the caller to delete such a capture.

## How to see it

Add this func to `cmd/size/main.go`. `go test -run TestShown .` then fails, since no test shows the message:

```go
func init() {
	if len(os.Args) > 99 {
		log.Print("too many directories named")
	}
}
```

Now write a capture for a subtest that does not exist. The same command passes, and should still fail:

```sh
mkdir -p cmd/size/testdata/shown/TestCommand
printf 'TestCommand/gone shows each state below.\n-- a state --\ntoo many directories named\n' \
  > cmd/size/testdata/shown/TestCommand/gone.txtar
go test -count=1 -run TestShown .
```
