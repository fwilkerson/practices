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
	// go-cmp splits two strings that share this much text.
	const wantID, gotID = "019b4a60-0000-7000-8000-00000000000a", "019b4a60-0000-7000-8000-00000000000b"
	want, got := uuid.MustParse(wantID), uuid.MustParse(gotID)
	tests := []struct {
		name string
		diff string
	}{
		{"two UUIDs", claim.Diff(want, got)},
		{"two pointers to UUIDs", claim.Diff(&want, &got)},
		{"two UUIDs in an any", claim.Diff(map[string]any{"id": want}, map[string]any{"id": got})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !claim.Holds(strings.Contains(tt.diff, wantID), strings.Contains(tt.diff, gotID)) {
				t.Errorf("Diff = %s; want both UUIDs as text", tt.diff)
			}
		})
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

func TestDiffSplitsLongStringsWhereTheyDiffer(t *testing.T) {
	const shared = "the payment of order 42 was captured at noon by "
	diff := claim.Diff(shared+"alice", shared+"bob")
	split := strings.Count(diff, shared) == 1
	if !claim.Holds(split, strings.Contains(diff, `"alice"`), strings.Contains(diff, `"bob"`)) {
		t.Errorf("Diff = %s; want the shared text once, then each ending", diff)
	}
}

func (circle) Equal(shape) bool { return true }

func (square) Equal(shape) bool { return true }
