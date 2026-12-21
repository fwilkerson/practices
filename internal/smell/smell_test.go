package smell

import (
	"slices"
	"testing"
)

func TestOf(t *testing.T) {
	for text, want := range map[string][]string{
		"Pause queries Closes for the time at which the range that is open now closes.":                 {Nested},
		"Tell a fault as the event that it stands for, in the words of the act that the step asks for.": {Nested},
		"Stock is what a restaurant's kitchen has sold out.":                                            {IsWhat},
		"landingRun matches the record of a landing whose code session's run kiln marked.":              {Chained},
		"It finds the monitor's name as that directory's.":                                              {EndsOnPoss},
		"PauseCmd pauses new orders for as long as For says, from now.":                                 nil,
		"ETagKey signs each page's ETag. Every node needs the same key.":                                nil,
		"The pprof and expvar packages register their handlers there.":                                  nil,
		"It waits 10 s. Then it asks the node whose lease ended for its row, which it reads.":           {Nested},
	} {
		if got := Of(text); !slices.Equal(got, want) {
			t.Errorf("Of(%q) = %q; want %q", text, got, want)
		}
	}
}
