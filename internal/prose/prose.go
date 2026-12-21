// Package prose lists the pieces of text that the prose agent judges, and records the pieces that passed. It also
// finds each message of a program that no capture holds. Command prose and repotest.Shown use it:
//
//	pieces, err := prose.List(agent, ".")   // agent is the text of .claude/agents/prose.md
//	// pieces[0] is {Reader: "comment", Path: "cmd/size/main.go", Line: 12, Key: "1f3a9c0e5b7d2a64"}
//
// The doc of command prose states what a piece is for each reader, what a piece's key holds, and when a reply
// passes a piece. A change to what a key holds makes a new key, which no pass in the [Record] covers.
package prose

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fwilkerson/practices"
)

// Reader is who reads a piece, which sets the tests the prose agent judges it by.
type Reader string

// The readers of the prose agent. A comment's reader has the code open, a doc's reader is new to the code, and the
// reader of shown text is the program's user.
const (
	comment Reader = "comment"
	doc     Reader = "doc"
	shown   Reader = "shown"
)

// Piece is one piece of text that the prose agent judges, at Line of the file at Path. Smells lists, with commas
// between, each pattern in its text that often marks a sentence its reader must read twice. The agent rules on each.
type Piece struct {
	Reader Reader
	Path   string
	Line   int
	Key    string
	Smells string
}

// String is the piece as command prose lists it, and as ParseListing reads it back.
func (p Piece) String() string {
	s := fmt.Sprintf("%-7s  %s:%d  %s", p.Reader, p.Path, p.Line, p.Key)
	if p.Smells != "" {
		s += "  smells: " + p.Smells
	}

	return s
}

// List returns each piece in paths, sorted by reader, then path and line. Each of paths is a file or a directory.
// agent is the prose agent's text, whose sections for each reader go in each piece's key.
func List(agent string, paths ...string) ([]Piece, error) {
	tests, err := readerTests(agent)
	if err != nil {
		return nil, err
	}

	var pieces []Piece
	for _, root := range paths {
		err := walk(root, func(path string) error {
			found, err := piecesOf(path, tests)
			pieces = append(pieces, found...)
			return err
		})
		if err != nil {
			return nil, err
		}
	}

	slices.SortFunc(pieces, func(a, b Piece) int {
		return cmp.Or(strings.Compare(string(a.Reader), string(b.Reader)), strings.Compare(a.Path, b.Path),
			a.Line-b.Line)
	})

	return slices.Compact(pieces), nil
}

// piecesOf returns the pieces of the file at path, or none for a file of another kind. Under testdata, only a
// capture holds pieces.
func piecesOf(path string, tests map[Reader]string) ([]Piece, error) {
	var read func(string, []byte, map[Reader]string) ([]Piece, error)
	switch {
	case isCapture(path):
		read = capturePieces
	case inTestdata(path):
		return nil, nil
	case filepath.Ext(path) == ".go":
		read = goPieces
	case filepath.Ext(path) == ".md":
		read = markdownPieces
	default:
		return nil, nil
	}

	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return read(filepath.ToSlash(path), src, tests)
}

// walk calls visit with the path of each file under root, or with root alone when it is a file. It skips vendor, and
// each directory whose name starts with . or _. It enters testdata, where only a capture is a piece.
func walk(root string, visit func(path string) error) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case !d.IsDir():
			return visit(path)
		case path == root:
			return nil
		case strings.HasPrefix(d.Name(), "."), strings.HasPrefix(d.Name(), "_"), d.Name() == "vendor":
			return filepath.SkipDir
		}

		return nil
	})
}

// inTestdata reports whether path lies under a directory named testdata.
func inTestdata(path string) bool {
	return slices.Contains(strings.Split(filepath.ToSlash(filepath.Dir(path)), "/"), "testdata")
}

// key is the hash of a piece of reader's, which holds text. code is the code that a comment is about, or "".
func key(reader Reader, tests map[Reader]string, text, code string) string {
	h := sha256.New()
	for _, part := range []string{string(reader), tests[reader], words(text), words(code)} {
		h.Write([]byte(part + "\x00"))
	}

	return hex.EncodeToString(h.Sum(nil))[:16]
}

// words is s with each run of space made one space, so a change of layout alone keeps a piece's key.
func words(s string) string { return strings.Join(strings.Fields(s), " ") }

// adopt is the command that brings a project's agent file up to date.
const adopt = "go run -mod=mod github.com/fwilkerson/practices/cmd/adopt"

// unmarked is the error for an agent file that lacks practices.ProseMark. Its verb is adopt, which refuses such a
// file.
const unmarked = ".claude/agents/prose.md lacks the comment line that ends the practices module's text. Move the " +
	"file away, run %s, then add your rules at the end of the new file."

// behind is the error for an agent file that lacks a reader's section. Its verbs are the section's heading and adopt.
const behind = ".claude/agents/prose.md lacks the section %s, so it is behind the practices module that go.mod " +
	"names. Run %s to bring it up to date."

// readerTests returns the part of agent that sets each reader's tests. That is the section headed by the reader's
// name, and every line below practices.ProseMark, where a project writes its own rules. It refuses an agent that
// lacks the mark or a reader's section, since a key without them would outlive a change to the tests.
func readerTests(agent string) (map[Reader]string, error) {
	_, own, marked := strings.Cut(agent, practices.ProseMark)
	if !marked {
		return nil, fmt.Errorf(unmarked, adopt)
	}

	tests := map[Reader]string{}
	for _, heading := range []string{"Comment", "Doc", "Shown"} {
		_, section, found := strings.Cut(agent, "\n## "+heading+"\n")
		if !found {
			return nil, fmt.Errorf(behind, heading, adopt)
		}

		section, _, _ = strings.Cut(section, "\n## ")
		tests[Reader(strings.ToLower(heading))] = section + own
	}

	return tests, nil
}
