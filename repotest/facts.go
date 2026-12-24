package repotest

import (
	"errors"
	"go/parser"
	"go/token"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/claim"
	"github.com/fwilkerson/practices/internal/style"
)

// Facts fails t when the package doc states a fact, such as a timeout, that the code no longer holds. Call it from a
// test of the package itself. facts maps a phrase of the doc to whether the code still agrees:
//
//	repotest.Facts(t, map[string]bool{"waits 10 s for a reply": wait == 10*time.Second})
//
// Facts also fails for a phrase that the package doc does not hold, so change the doc and its phrase together.
func Facts(t testing.TB, facts map[string]bool) {
	t.Helper()
	doc, err := packageDoc()
	claim.Must(t, err)

	for _, phrase := range slices.Sorted(maps.Keys(facts)) {
		switch {
		case !strings.Contains(doc, onOneLine(phrase)):
			t.Errorf("the package doc no longer says %q. State it there, or drop its row.", phrase)
		case !facts[phrase]:
			t.Errorf("the package doc says %q, which the code no longer holds. Change the doc and its row together.",
				phrase)
		}
	}
}

// onOneLine lets Facts find a phrase that a line break of the doc splits.
func onOneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

func packageDoc() (string, error) {
	var docs []string
	for _, file := range style.Files(".", "*.go") {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}

		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ParseComments|parser.PackageClauseOnly)
		if err != nil {
			return "", err
		}

		docs = append(docs, parsed.Doc.Text())
	}

	doc := onOneLine(strings.Join(docs, " "))
	if doc == "" {
		return "", errors.New("no Go file beside this test has a package doc: write one, or call Facts from the " +
			"package that has it")
	}

	return doc, nil
}
