package claim_test

import (
	"strings"
	"testing"
	"time"
	"uuid"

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

// With a Comparer in place of the Transformer, go-cmp prints the bytes of a UUID that is in an any.
func TestDiffShowsUUIDAsText(t *testing.T) {
	const wantID, gotID = "47506559-8d0b-4c5e-9f0a-3b1f6b1f0001", "47506559-8d0b-4c5e-9f0a-3b1f6b1f0002"
	want := map[string]any{"id": uuid.MustParse(wantID)}
	got := map[string]any{"id": uuid.MustParse(gotID)}

	diff := claim.Diff(want, got)
	if !claim.Holds(strings.Contains(diff, wantID), strings.Contains(diff, gotID)) {
		t.Errorf("Diff = %s; want both UUIDs as text", diff)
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
