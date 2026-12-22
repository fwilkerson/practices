package claim_test

import (
	"fmt"
	"time"

	"github.com/fwilkerson/practices/claim"
)

type payment struct {
	Status  string
	Version int
}

func ExampleDiff() {
	want := payment{Status: "captured", Version: 4}
	got := payment{Status: "authorized", Version: 4}
	fmt.Println("same payment differs:", claim.Diff(want, want) != "")
	fmt.Println("other status differs:", claim.Diff(want, got) != "")

	// Diff reads the unexported field at, and finds the location that time.Time's Equal method ignores.
	type stamp struct{ at time.Time }
	noon := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	newYork := noon.In(time.FixedZone("EST", -5*60*60))
	fmt.Println("other location differs:", claim.Diff(stamp{noon}, stamp{newYork}) != "")
	// Output:
	// same payment differs: false
	// other status differs: true
	// other location differs: true
}

func ExampleHolds() {
	p := payment{Status: "authorized", Version: 2}
	fmt.Println(claim.Holds(p.Status == "authorized", p.Version == 2))
	fmt.Println(claim.Holds(p.Status == "authorized", p.Version == 3))
	// Output:
	// true
	// false
}
