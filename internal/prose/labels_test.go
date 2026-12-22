package prose

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/claim"
)

// sheet is a labels sheet of three items: a comment that fails, a doc that passes, and an example.
const sheet = `# Labels

## 1. comment: shop/order.go:3

Use: test
Piece: Total is what
Verdict: fail

` + "`" + `` + "`" + `` + "`" + `go
// Total is what the order costs.
func Total() int { return 1 }
` + "`" + `` + "`" + `` + "`" + `

Label: Fail, a riddle.

## 2. doc: README.md:3

Use: test
Piece: Shop sells food
Verdict: pass

` + "`" + `` + "`" + `` + "`" + `text
# Shop

Shop sells food.
` + "`" + `` + "`" + `` + "`" + `

Label: Pass

## 3. shown: shop.txt:2

Use: example
Piece: no such order
Verdict: fail

State: A diner opened an order that does not exist.

` + "`" + `` + "`" + `` + "`" + `text
no such order
` + "`" + `` + "`" + `` + "`" + `
`

func TestBlind(t *testing.T) {
	labels, err := ParseLabels(sheet)
	claim.Must(t, err)
	if want := "Total is what the order costs."; len(labels) != 3 || labels[0].Text != want {
		t.Fatalf("ParseLabels = %+v; want 3 items, the first with the text %q", labels, want)
	}

	blind, items, at := Blind(labels)
	if len(items) != 2 || strings.Contains(blind, "Verdict") {
		t.Fatalf("Blind kept %d items, or a verdict; want the 2 test items alone:\n%s", len(items), blind)
	}

	lines := strings.Split(blind, "\n")
	for i, n := range pieceLines(blind) {
		inside := n >= at[i][0] && n < at[i][1]
		if !inside || !strings.Contains(lines[n-1], items[i].Piece) {
			t.Errorf("item %d: its piece is at line %d, %q, outside lines %v", items[i].N, n, lines[n-1], at[i])
		}
	}
}

func TestParseLabelsRefuses(t *testing.T) {
	if _, err := ParseLabels(strings.Replace(sheet, "Piece: Total is what", "Piece: nowhere", 1)); err == nil {
		t.Error("ParseLabels took an item whose Piece is in no line of its block")
	}
}

func TestScore(t *testing.T) {
	labels, _ := ParseLabels(sheet)
	blind, _, _ := Blind(labels)
	at := pieceLines(blind)
	oracle := fmt.Sprintf("%s:%d  fail: clear\n", BlindName, at[0])
	wrong := fmt.Sprintf("%s:%d  fail: clear\n", BlindName, at[1])
	for name, tc := range map[string]struct{ reply, want string }{
		"an oracle":                 {oracle, "run 1: failed 1 of the 1 pieces you failed, and passed 1 of the 1 you passed\n"},
		"a null":                    {"", "#1, which you failed: passed in 1 of 1 runs"},
		"a reply that fails a pass": {oracle + wrong, "#2, which you passed: failed in 1 of 1 runs"},
	} {
		if got := Score(labels, []string{tc.reply}); !strings.Contains(got, tc.want) {
			t.Errorf("%s: Score =\n%s\nwant it to hold %q", name, got, tc.want)
		}
	}
}

// pieceLines returns the line that each item of blind, a sheet that Blind wrote, names for its piece.
func pieceLines(blind string) []int {
	var lines []int
	for _, m := range regexp.MustCompile(BlindName+`:(\d+)\.`).FindAllStringSubmatch(blind, -1) {
		n, _ := strconv.Atoi(m[1])
		lines = append(lines, n)
	}

	return lines
}
