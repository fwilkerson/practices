// Command prose lists the pieces of text that the prose agent has yet to judge, and records the ones it passed:
//
//	$ go tool prose . > pieces.txt
//	$ cat pieces.txt
//	comment  cmd/size/main.go:12  1f3a9c0e5b7d2a64
//	doc      README.md:3  9c2e41d07a5f3b18
//	shown    cmd/health/testdata/shown/TestFailures.txtar:3  77ab0c9d1e2f3a45
//
// Give the prose agent the list, with "judge these pieces". Save its reply to a file, then record what it passed:
//
//	$ go tool prose -record pieces.txt < reply.txt
//	2 passed, and are recorded. 1 failed.
//
// It lists the pieces of each file or directory it is given, or of the working directory. -all lists every piece,
// passed or not. Each line holds the piece's reader, its path and line, and its key. The reader sets the tests the
// agent judges the piece by:
//
//   - comment: a comment of a Go file, but for the package's doc. A comment that holds only directives is no piece,
//     and neither is the output of an Example. A generated file has none.
//   - doc: a package's doc, and a paragraph, a list item or a table of a Markdown file. A heading is no piece, and
//     neither is a code block, an HTML comment or a front matter.
//   - shown: a line of a state in a capture, the file that package capture writes for a test. The capture's first
//     line, a line that names a state and a blank line are no piece.
//
// It skips vendor, and each directory whose name starts with . or _. Under testdata, only a capture holds pieces.
//
// # The record
//
// A piece's key is a hash of its reader, its text, and the section of .claude/agents/prose.md that sets its reader's
// tests. That section holds the project's own rules too, below the agent's last line. A comment's key also holds the
// code the comment is about: the declarations and statements that go/ast's CommentMap gives it. Layout changes no key.
//
// So the next run leaves out each piece that passed, until its text changes, or the code a comment is about, or its
// reader's tests. A change to the project's own rules lists every piece again. A module with no agent file takes
// each reader's tests from the practices module's agent. An agent file that lacks a reader's section is refused, with
// the fix.
//
// A piece passes when the reply judged its file, and fails no line of the piece. A line such as "README.md  judged
// 4, passed 3" judges a file. A piece's lines run up to the next piece of the list in its file. The counts must fit
// the list. The first is the count of the file's pieces in the list, and the second is the count the reply left
// unfailed. The reply must also fail no line above the file's first piece in the list. Otherwise the command prints
// why, and records no piece of that file, since the reply may have skipped one. Give -record the list that the agent
// judged, since the reply names each piece by the line it has in that list. Two pieces with the same text share a
// key, so a reply that fails one of them fails both.
//
// The record lives in the user's cache directory, as a file for each piece that passed. So each worktree and session
// on the machine skips what another recorded, a review sees no record, and two branches never conflict over one.
// Another machine has no record, so go tool prose lists each piece there again.
//
// # Smells
//
// A line may end with the smells of its piece, which package smell finds:
//
//	comment  order/order.go:10  1f3a9c0e5b7d2a64  smells: is what
//
// A smell is a pattern that often marks a sentence its reader must read twice, such as clauses nested in clauses.
// The agent rules on each smell, and passes or fails the sentence it marks. A smell changes no key.
//
// # Labels
//
// A labels sheet holds pieces that agents wrote, each with a person's verdict. -labels prints the sheet's test items,
// without their verdicts, for the prose agent to judge. Save each of its replies to a file. -score then compares the
// replies with the verdicts:
//
//	$ go tool prose -labels labels.md > blind.md
//	$ go tool prose -score labels.md reply1.txt reply2.txt
//	run 1: failed 25 of the 28 pieces you failed, and passed 9 of the 9 you passed
//	#45, which you failed: passed in 2 of 2 runs
//
// The labels sheet's own header says what each item's lines mean.
//
// # Messages that no capture holds
//
// With -unshown, it lists each message of the module's code that no capture holds, and exits 1 if it lists one:
//
//	$ go tool prose -unshown
//	order/order.go:31: "no order %d"
//	Show each message in a test, with package capture, or end its line with //prose:internal if no user sees it.
//
// A message is a string constant that shows text, as the argument of a call or the value of a field. It sits in a Go
// file of the module that is neither a test nor generated. Its text holds a letter outside the verbs of a format. An
// argument shows text when it goes to a parameter of one of these:
//
//   - a func of fmt, log or testing that prints, such as fmt.Errorf
//   - errors.New, the error of http.Error, and a usage of package flag
//   - panic, print and println
//   - a func of the module that passes the parameter on, unchanged, to such a parameter
//
// A field shows text when a func of the module passes the field's value, unchanged, to such a parameter. A sum of
// strings that holds a constant is one message, a format whose fixed parts are the sum's constants.
//
// A capture holds a message when one of its states holds the message's text. A format matches by its fixed parts, in
// order, with anything between them. Each run of space counts as one space. The comment //prose:internal, on the
// message's line or the line above, marks one that no user sees.
//
// Package capture writes the captures. repotest.Shown fails when a file's count of such messages differs from the
// count that the project's root test holds.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/fwilkerson/practices"
	"github.com/fwilkerson/practices/internal/prose"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("prose: ")
	all := flag.Bool("all", false, "list every piece, passed or not")
	record := flag.String("record", "", "record each piece that the prose agent's reply passes: give the file "+
		"that holds the list here, and the reply on standard input")
	unshown := flag.Bool("unshown", false, "list each message of the module that no capture holds")
	labels := flag.String("labels", "", "print the test items of the labels sheet named here, with no verdict, "+
		"for the prose agent to judge")
	score := flag.String("score", "", "score the prose agent's replies, the files named after the flags, against "+
		"the labels sheet named here")
	flag.Parse()

	var err error
	switch {
	case *unshown:
		err = listUnshown()
	case *record != "":
		err = recordReply(*record, os.Stdin)
	case *labels != "":
		err = blind(*labels)
	case *score != "":
		err = scoreReplies(*score, flag.Args())
	default:
		err = list(flag.Args(), *all)
	}

	if err != nil {
		log.Fatal(err)
	}
}

// list prints each piece under paths that no pass covers, or every piece with all.
func list(paths []string, all bool) error {
	if len(paths) == 0 {
		paths = []string{"."}
	}

	agent, err := agentText()
	if err != nil {
		return err
	}

	pieces, err := prose.List(agent, paths...)
	if err != nil {
		return err
	}

	record, err := prose.OpenRecord()
	if err != nil {
		return err
	}

	for _, p := range pieces {
		if all || !record.Passed(p.Key) {
			fmt.Println(p)
		}
	}

	return nil
}

// recordReply records each piece of the list in the file at listFile that the prose agent's reply passes.
func recordReply(listFile string, reply io.Reader) error {
	listing, err := os.ReadFile(listFile)
	if err != nil {
		return err
	}

	listed, err := prose.ParseListing(string(listing))
	if err != nil {
		return err
	}

	text, err := io.ReadAll(reply)
	if err != nil {
		return err
	}

	record, err := prose.OpenRecord()
	if err != nil {
		return err
	}

	passed, failed, unfit := prose.Passes(listed, string(text))
	for _, p := range passed {
		if err := record.Pass(p.Key); err != nil {
			return err
		}
	}

	fmt.Printf("%d passed, and are recorded. %d failed.\n", len(passed), len(failed))
	for _, why := range unfit {
		fmt.Println(why)
	}

	if left := len(listed) - len(passed) - len(failed); left > 0 {
		fmt.Printf("Pieces left unrecorded: %d. The reply did not judge their file, or its counts do not fit the "+
			"list. Run go tool prose to list them again, and give that list to the prose agent.\n", left)
	}

	return nil
}

// readLabels returns the items of the labels sheet at path.
func readLabels(path string) ([]prose.Label, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return prose.ParseLabels(string(src))
}

// blind prints the sheet of the test items of the labels sheet at path, with no verdict.
func blind(path string) error {
	labels, err := readLabels(path)
	if err == nil {
		sheet, _, _ := prose.Blind(labels)
		fmt.Print(sheet)
	}

	return err
}

// scoreReplies prints how far the agent's replies, in the files at replies, agree with the labels sheet at path.
func scoreReplies(path string, replies []string) error {
	labels, err := readLabels(path)
	if err != nil {
		return err
	}

	var texts []string
	for _, r := range replies {
		text, err := os.ReadFile(r)
		if err != nil {
			return err
		}

		texts = append(texts, string(text))
	}

	fmt.Print(prose.Score(labels, texts))
	return nil
}

// listUnshown prints each message of the module that no capture holds, with the fix, and exits 1 if it prints one.
func listUnshown() error {
	_, unshown, err := prose.Unshown(".")
	if err != nil {
		return err
	}

	for _, l := range unshown {
		fmt.Printf("%s:%d: %q\n", l.Path, l.Line, l.Text)
	}

	if len(unshown) > 0 {
		fmt.Printf("Show each message in a test, with package capture, or end its line with %s if no user sees "+
			"it.\n", prose.Internal)
		os.Exit(1)
	}

	return nil
}

// agentText returns the prose agent of the module that holds the working directory, with the project's own rules.
// Where the module has none, it is the practices module's agent.
func agentText() (string, error) {
	for dir, _ := os.Getwd(); ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			agent, err := os.ReadFile(filepath.Join(dir, ".claude", "agents", "prose.md"))
			if errors.Is(err, fs.ErrNotExist) {
				return practices.ProseAgent, nil
			}

			return string(agent), err
		}

		if dir == filepath.Dir(dir) {
			return practices.ProseAgent, nil
		}
	}
}
