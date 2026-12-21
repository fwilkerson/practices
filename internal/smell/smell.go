// Package smell finds the patterns that often mark a sentence its reader must read twice. A smell is no fault: the
// prose agent reads each sentence a smell names, and passes or fails it.
//
//	smell.Of("Pause queries Closes for the time at which the range that is open now closes.")
//	// [nested clauses]
package smell

import (
	"regexp"
	"slices"
	"strings"
)

// The smells, as the prose agent and a writer see them.
const (
	Nested     = "nested clauses"
	IsWhat     = "is what"
	Chained    = "chained possessives"
	EndsOnPoss = "ends on a possessive"
)

var (
	relative = regexp.MustCompile(`(?i)\b(which|whose|whom)\b` +
		`|\b(the|a|an|each|every|any|its|their) \w+( \w+)? that\b`)
	prepWhich   = regexp.MustCompile(`(?i)\b(at|in|of|on|to|for|by|during|from|with|under) (which|whom)\b`)
	isWhat      = regexp.MustCompile(`(?i)\b(is|are|was|were) what\b`)
	chained     = regexp.MustCompile(`\b\w{2,}'s\b(\s+\w+){0,2}\s+\w{2,}'s\b|\bwhose\b(\s+\w+){0,3}\s+\w+'s\b`)
	endsOnPoss  = regexp.MustCompile(`\w's[.;:!?]?$`)
	sentenceEnd = regexp.MustCompile(`[.!?]\s+`)
)

// Of returns the smells of text, a comment, a paragraph or a line, each once.
func Of(text string) []string {
	var found []string
	add := func(s string, hit bool) {
		if hit && !slices.Contains(found, s) {
			found = append(found, s)
		}
	}

	for _, s := range sentences(text) {
		add(Nested, len(relative.FindAllString(s, -1)) >= 2 || prepWhich.MatchString(s))
		add(IsWhat, isWhat.MatchString(s))
		add(Chained, chained.MatchString(s))
		add(EndsOnPoss, endsOnPoss.MatchString(s))
	}

	return found
}

// sentences makes each run of space in text one space, then splits the text after each ".", "?" or "!" that a space
// follows.
func sentences(text string) []string {
	text = strings.Join(strings.Fields(text), " ")
	var out []string
	start := 0
	for _, loc := range sentenceEnd.FindAllStringIndex(text, -1) {
		out = append(out, text[start:loc[0]+1])
		start = loc[1]
	}

	return append(out, text[start:])
}
