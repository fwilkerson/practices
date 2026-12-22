package claim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/fwilkerson/practices/claim"
)

type circle struct{}

type shape interface{ Equal(other shape) bool }

type square struct{}

func TestDiffReportsTwoTypesThatEqualAccepts(t *testing.T) {
	if diff := claim.Diff([]shape{circle{}}, []shape{square{}}); diff == "" {
		t.Error(`Diff of a circle and a square = ""; want a difference`)
	}
}

// TestDiffShowsWhatEqualIgnores holds Diff to printing the values that differ, not the addresses of their pointers.
func TestDiffShowsWhatEqualIgnores(t *testing.T) {
	type order struct{ at *time.Time }
	utc := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	est := utc.In(time.FixedZone("EST", -5*60*60))

	got := claim.Diff([]*order{{at: &utc}}, []*order{{at: &est}})
	if !claim.Holds(strings.Contains(got, "12:00:00 +0000 UTC"), strings.Contains(got, "07:00:00 -0500 EST")) {
		t.Errorf("Diff = %s; want noon in UTC and 7:00 in EST", got)
	}
}

func (circle) Equal(shape) bool { return true }

func (square) Equal(shape) bool { return true }
