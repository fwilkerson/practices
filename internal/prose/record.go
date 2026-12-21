package prose

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Record is the set of pieces that passed, by key. It lives in the user's cache directory, as an empty file for each
// key. So each checkout and session on the machine shares it, and two that record at once never clash.
type Record struct{ dir string }

// OpenRecord returns the Record under the user's cache directory, such as ~/Library/Caches/practices/prose on macOS.
func OpenRecord() (Record, error) {
	cache, err := os.UserCacheDir()
	return Record{dir: filepath.Join(cache, "practices", "prose")}, err
}

// Passed reports whether the piece of key passed.
func (r Record) Passed(key string) bool {
	_, err := os.Stat(r.path(key))
	return err == nil
}

// Pass records that the piece of key passed.
func (r Record) Pass(key string) error {
	if err := os.MkdirAll(filepath.Dir(r.path(key)), 0o755); err != nil {
		return err
	}

	return os.WriteFile(r.path(key), nil, 0o644)
}

// path is the file that records key.
func (r Record) path(key string) string { return filepath.Join(r.dir, key[:2], key) }

// listed matches a line that command prose lists: the reader, the path and line, the key, then any smells.
var listed = regexp.MustCompile(`^(comment|doc|shown)\s+(\S+):(\d+)\s+([0-9a-f]{16})(?:\s+smells: (.+))?$`)

// noList is the error for a line of a list that command prose did not print. Its verbs are the line's number and text.
const noList = "line %d of the list is no line that go tool prose prints: %q. Give -record the list that go tool " +
	"prose printed, and the agent's reply on standard input."

// ParseListing returns the pieces of a listing that command prose printed. It refuses a line of another form.
func ParseListing(listing string) ([]Piece, error) {
	var pieces []Piece
	for i, line := range strings.Split(strings.TrimSpace(listing), "\n") {
		m := listed.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			return nil, fmt.Errorf(noList, i+1, line)
		}

		n, _ := strconv.Atoi(m[3])
		pieces = append(pieces, Piece{Reader: Reader(m[1]), Path: m[2], Line: n, Key: m[4], Smells: m[5]})
	}

	return pieces, nil
}

// The lines of the prose agent's reply that Passes reads. A failure starts with the piece's path and line, then
// fail:, and the line for each file judged names the file, then the counts. Either may start with a list mark, and
// may hold its path in a code span.
var (
	failLine   = regexp.MustCompile("(?m)^[-*\\s`]*([^\\s`:]+):(\\d+)\\S*\\s+fail:")
	judgedLine = regexp.MustCompile("(?m)^[-*\\s`]*([^\\s`]+)`?\\s+judged (\\d+), passed (\\d+)")
)

// Passes returns the pieces of listed that reply passes, and those it fails. reply is the prose agent's reply to
// listed. A piece passes when the reply names its file in a judged line, and fails no line of the piece. A piece's
// lines run up to the next piece of listed in the file. A piece whose file the reply never judged is in neither. A
// piece that shares its key with a piece the reply fails is failed too.
//
// unfit holds a sentence for each file whose judged line does not fit listed. No piece of such a file passes, since
// the reply may have skipped one. A judged line fits when all of these hold:
//
//   - It judged as many pieces as listed holds for the file.
//   - It passed as many pieces as the reply left unfailed.
//   - The reply fails no line above the file's first piece.
func Passes(listed []Piece, reply string) (passed, failed []Piece, unfit []string) {
	fails, stray := failures(listed, reply)
	counts := map[string][2]int{}
	for _, m := range judgedLine.FindAllStringSubmatch(reply, -1) {
		judged, _ := strconv.Atoi(m[2])
		pass, _ := strconv.Atoi(m[3])
		counts[m[1]] = [2]int{judged, pass}
	}

	for path, pieces := range byFile(listed) {
		said, ok := counts[path]
		if !ok {
			continue
		}

		var unfailed []Piece
		for _, p := range pieces {
			if fails[p] {
				failed = append(failed, p)
			} else {
				unfailed = append(unfailed, p)
			}
		}

		if why := misfit(said, len(pieces), len(unfailed), stray[path]); why != "" {
			unfit = append(unfit, path+": "+why)
			continue
		}

		passed = append(passed, unfailed...)
	}

	passed, repeats := unrepeated(passed, failed)
	return passed, append(failed, repeats...), unfit
}

// unrepeated splits passed into the pieces whose key no piece of failed holds, and the rest. Two pieces with one
// text share a key, so a pass of one would cover the other, which the reply failed.
func unrepeated(passed, failed []Piece) (kept, repeats []Piece) {
	failedKeys := map[string]bool{}
	for _, p := range failed {
		failedKeys[p.Key] = true
	}

	for _, p := range passed {
		if failedKeys[p.Key] {
			repeats = append(repeats, p)
		} else {
			kept = append(kept, p)
		}
	}

	return kept, repeats
}

// byFile yields the pieces of listed for each file, in the order that listed first names each file.
func byFile(listed []Piece) func(yield func(string, []Piece) bool) {
	return func(yield func(string, []Piece) bool) {
		of := map[string][]Piece{}
		var order []string
		for _, p := range listed {
			if _, ok := of[p.Path]; !ok {
				order = append(order, p.Path)
			}

			of[p.Path] = append(of[p.Path], p)
		}

		for _, path := range order {
			if !yield(path, of[path]) {
				return
			}
		}
	}
}

// failures returns the pieces of listed that reply fails. stray holds each file of listed in which reply fails a
// line above the first piece, which is a line of no piece.
func failures(listed []Piece, reply string) (fails map[Piece]bool, stray map[string]bool) {
	fails, stray = map[Piece]bool{}, map[string]bool{}
	for _, m := range failLine.FindAllStringSubmatch(reply, -1) {
		n, _ := strconv.Atoi(m[2])
		if p, ok := pieceAt(listed, m[1], n); ok {
			fails[p] = true
		} else {
			stray[m[1]] = true
		}
	}

	return fails, stray
}

// misfit says why a reply's judged line for a file does not fit the list, or "" where it fits. said holds the
// counts the line gives, judged then passed. The list holds listed pieces of the file, and the reply left unfailed
// of them unfailed. stray reports a failure above the file's first piece.
func misfit(said [2]int, listed, unfailed int, stray bool) string {
	switch {
	case stray:
		return "the reply fails a line above the file's first piece in the list"
	case said[0] != listed:
		return fmt.Sprintf("the reply says it judged %d, but the list holds %d of the file's pieces", said[0], listed)
	case said[1] != unfailed:
		return fmt.Sprintf("the reply says it passed %d, but it fails no line of %d of the file's pieces", said[1],
			unfailed)
	}

	return ""
}

// pieceAt returns the piece of listed in the file at path whose lines hold line: the last that starts at or before
// it. ok is false where none does.
func pieceAt(listed []Piece, path string, line int) (at Piece, ok bool) {
	for _, p := range listed {
		if p.Path != path || p.Line > line {
			continue
		}

		if !ok || p.Line > at.Line {
			at, ok = p, true
		}
	}

	return at, ok
}
