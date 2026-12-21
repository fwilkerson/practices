package prose

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Label is one item of a labels sheet: a piece of text an agent wrote, and a person's verdict on it. Use is example
// for an item the agent's text quotes, test for one held back to score the agent, or skip. Verdict is pass, fail or
// skip. Piece is the start of the judged text in View, the item's fenced block. Text is the whole piece. Notes holds
// the lines between the fields and the block, such as a capture's State.
type Label struct {
	N                   int
	Reader              Reader
	Use, Verdict, Piece string
	Notes, View, Text   string
}

// The parts of a labels sheet that ParseLabels reads.
var (
	labelHead  = regexp.MustCompile(`(?m)^## (\d+)\. (comment|doc|shown): .*$`)
	labelField = regexp.MustCompile(`(?m)^(Use|Piece|Verdict): (.*)$`)
	labelView  = regexp.MustCompile("(?s)\n(```\\w*\n.*?\n```)\n")
)

// noPiece is the error for an item whose Piece is not in its block. Its verbs are the item's number and the Piece.
const noPiece = "item %d of the labels: its Piece, %q, is in no line of its block"

// ParseLabels returns the items of src, a labels sheet. Each item starts with a heading such as
// "## 5. comment: kiln/internal/git/git.go:512", then the lines Use, Piece and Verdict. It returns an error for the
// first item whose Piece is in no line of its fenced block.
func ParseLabels(src string) ([]Label, error) {
	heads := labelHead.FindAllStringSubmatchIndex(src, -1)
	var labels []Label
	for i, h := range heads {
		end := len(src)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}

		l, err := parseLabel(src[h[0]:end])
		if err != nil {
			return nil, err
		}

		labels = append(labels, l)
	}

	return labels, nil
}

// parseLabel returns the Label in item, the text from one heading to the next. It returns an error when the item's
// Piece is in no line of its fenced block.
func parseLabel(item string) (Label, error) {
	head := labelHead.FindStringSubmatch(item)
	l := Label{Reader: Reader(head[2])}
	l.N, _ = strconv.Atoi(head[1])
	fields := map[string]string{}
	for _, m := range labelField.FindAllStringSubmatch(item, -1) {
		fields[m[1]] = strings.TrimSpace(m[2])
	}

	l.Use, l.Piece, l.Verdict = fields["Use"], fields["Piece"], strings.ToLower(fields["Verdict"])
	if v := labelView.FindStringSubmatchIndex(item); v != nil {
		l.View = item[v[2]:v[3]]
		_, after, _ := strings.Cut(item[:v[0]], "\nVerdict: ")
		_, l.Notes, _ = strings.Cut(after, "\n")
		l.Notes = strings.TrimSpace(l.Notes)
	}

	l.Text = pieceText(l.Reader, l.View, l.Piece)
	if l.Text == "" {
		return l, fmt.Errorf(noPiece, l.N, l.Piece)
	}

	return l, nil
}

// pieceText returns the piece of view, a fenced block, at the first line that holds piece, or "" when no line does.
// A comment's piece is its whole comment, even the lines above that one. A doc's piece runs to the next blank line,
// list item or fence. A shown piece is that line alone.
func pieceText(reader Reader, view, piece string) string {
	lines := strings.Split(view, "\n")
	at := -1
	for i, line := range lines {
		if piece != "" && strings.Contains(line, piece) {
			at = i
			break
		}
	}

	if at < 0 {
		return ""
	}

	switch reader {
	case comment:
		return commentAt(lines, at)
	case doc:
		end := at + 1
		for end < len(lines) && !endsDoc(lines[end]) {
			end++
		}

		return strings.Join(lines[at:end], "\n")
	}

	return lines[at]
}

// endsDoc reports whether line ends a doc's piece: a blank line, a list item or a fence.
func endsDoc(line string) bool {
	return strings.TrimSpace(line) == "" || listItem.MatchString(line) || strings.HasPrefix(line, "```")
}

// lineComment matches a line that holds a comment, and captures the comment's text.
var lineComment = regexp.MustCompile(`^\s*//\s?(.*)$|//\s?(.*)$`)

// commentAt returns the text of the comment on lines[at]. A comment after code is that line's comment alone. A
// comment on its own line takes in each comment line next to it, above and below.
func commentAt(lines []string, at int) string {
	own := func(i int) bool {
		return i >= 0 && i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "//")
	}
	if !own(at) {
		m := lineComment.FindStringSubmatch(lines[at])
		return strings.TrimSpace(m[1] + m[2])
	}

	start, end := at, at
	for own(start - 1) {
		start--
	}

	for own(end + 1) {
		end++
	}

	var text []string
	for _, line := range lines[start : end+1] {
		text = append(text, lineComment.FindStringSubmatch(line)[1])
	}

	return strings.Join(text, " ")
}

// BlindName is the name of the sheet that Blind writes, by which the agent's reply names each piece.
const BlindName = "blind.md"

// blindHead opens the sheet that Blind writes. Its verb is BlindName.
const blindHead = "# Pieces to judge\n\nJudge each piece below as its reader, by the tests that your text gives that " +
	"reader. The block under each piece is all the code and text there is, so read no other file. Name a piece by " +
	"%[1]s and the line its item names. End with one line, \"%[1]s  judged N, passed M\".\n"

// Blind returns a sheet of the test items of labels, with no verdicts, for the agent to judge. It also returns those
// items in the sheet's order. For each item, at holds the line of its heading and the line after its last line.
func Blind(labels []Label) (sheet string, items []Label, at [][2]int) {
	var b strings.Builder
	fmt.Fprintf(&b, blindHead, BlindName)
	for _, l := range labels {
		if l.Use != "test" {
			continue
		}

		start := strings.Count(b.String(), "\n") + 2
		fmt.Fprintf(&b, "\n## %d. %s\n\n", l.N, l.Reader)
		if l.Notes != "" {
			b.WriteString(l.Notes + "\n\n")
		}

		piece := strings.Count(b.String(), "\n") + 3 + lineOf(l.View, l.Piece)
		fmt.Fprintf(&b, "The piece is at %s:%d.", BlindName, piece)
		if s := smells(l.Text); s != "" {
			fmt.Fprintf(&b, " Its smells: %s. Rule on each, by quoting its sentence.", s)
		}

		b.WriteString("\n\n" + l.View + "\n")
		items, at = append(items, l), append(at, [2]int{start, strings.Count(b.String(), "\n") + 1})
	}

	return b.String(), items, at
}

// lineOf returns the index of the first line of view that holds piece.
func lineOf(view, piece string) int {
	for i, line := range strings.Split(view, "\n") {
		if strings.Contains(line, piece) {
			return i
		}
	}

	return 0
}

// The lines that Score writes. Each verb is a count, except a run's number after "run" and an item's after "#".
const (
	scoreRun    = "run %d: failed %d of the %d pieces you failed, and passed %d of the %d you passed\n"
	scoreMissed = "#%d, which you failed: passed in %d of %d runs\n"
	scoreWrong  = "#%d, which you passed: failed in %d of %d runs\n"
	scoreSmells = "smells mark %d of the %d pieces you failed, and %d of the %d you passed\n"
)

// Score returns how far the agent's replies to the sheet that Blind wrote agree with labels. It gives each run's
// counts, then each test item that a run judged unlike its label, then how many of all labeled items smell.
func Score(labels []Label, replies []string) string {
	_, items, at := Blind(labels)
	failedIn := make([]int, len(items))
	var b strings.Builder
	for r, reply := range replies {
		failed := blindFails(reply, at)
		var fails, caught, passes, kept int
		for i, l := range items {
			if failed[i] {
				failedIn[i]++
			}

			switch {
			case l.Verdict == "fail":
				fails++
				caught += btoi(failed[i])
			case l.Verdict == "pass":
				passes++
				kept += btoi(!failed[i])
			}
		}

		fmt.Fprintf(&b, scoreRun, r+1, caught, fails, kept, passes)
	}

	for i, l := range items {
		switch {
		case l.Verdict == "fail" && failedIn[i] < len(replies):
			fmt.Fprintf(&b, scoreMissed, l.N, len(replies)-failedIn[i], len(replies))
		case l.Verdict == "pass" && failedIn[i] > 0:
			fmt.Fprintf(&b, scoreWrong, l.N, failedIn[i], len(replies))
		}
	}

	return b.String() + smellCounts(labels)
}

// blindFails reports, for each span of lines in at, whether reply fails a line in that span.
func blindFails(reply string, at [][2]int) []bool {
	failed := make([]bool, len(at))
	for _, m := range failLine.FindAllStringSubmatch(reply, -1) {
		n, _ := strconv.Atoi(m[2])
		for i, span := range at {
			failed[i] = failed[i] || n >= span[0] && n < span[1]
		}
	}

	return failed
}

// smellCounts returns the line that says how many of the labeled items smell, among those failed and those passed.
func smellCounts(labels []Label) string {
	count := map[string][2]int{}
	for _, l := range labels {
		c := count[l.Verdict]
		c[0]++
		c[1] += btoi(smells(l.Text) != "")
		count[l.Verdict] = c
	}

	return fmt.Sprintf(scoreSmells, count["fail"][1], count["fail"][0], count["pass"][1], count["pass"][0])
}

func btoi(b bool) int {
	if b {
		return 1
	}

	return 0
}
