package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/capture"
	"github.com/fwilkerson/practices/claim"
)

// The six levels of for and if in nested cost 1+2+3+4+5+6.
var nested = "func f(a, b int) {\n" + strings.Repeat("for range a {\nif a > b {\n", 3) + strings.Repeat("}\n", 7)

var twoWithOneBody = "func f(a int) int {\n" + strings.Repeat("a += 1\n", 7) + "return a\n}\n\n" +
	"func g(b int) int {\n" + strings.Repeat("b += 2\n", 7) + "return b\n}\n"

type checkCase struct {
	src  string
	want []string
}

func TestComplexity(t *testing.T) {
	testCheckFile(t, map[string]checkCase{
		"each level of nesting costs one more": {
			src:  nested,
			want: []string{"f has a cognitive complexity of 21, over 15"},
		},
		"a switch counts as its costliest case": {
			src: "func f(v any, a int) {\nswitch v.(type) {\n" + strings.Repeat("case T:\nif a > 0 {\na++\n}\n", 20) + "}\n}\n",
		},
		"every kind of switch counts as its costliest case": {
			src: "func f(a int) {\nswitch a {\n" + strings.Repeat("case 1:\nif a > 0 {\n}\n", 20) + "}\nselect {\n" +
				strings.Repeat("case <-c:\nif a > 0 {\n}\n", 20) + "}\n}\n",
		},
		"a case nests its body": {
			src:  "func f(a int) {\nif a > 0 {\n}\n" + strings.Repeat("switch a {\ncase 1:\nif a > 0 {\n}\n}\n", 5) + "}\n",
			want: []string{"f has a cognitive complexity of 16, over 15"},
		},
		"a chain in a loop's header costs too": {
			src: "func f(a, b bool) {\n" + strings.Repeat("for a && b {\n}\n", 4) +
				strings.Repeat("for range g(a && b) {\n}\n", 4) + "}\n",
			want: []string{"f has a cognitive complexity of 16, over 15"},
		},
		"a chain in a switch's header costs too": {
			src: "func f(a, b bool) {\n" + strings.Repeat("switch g(a || b) {\n}\n", 4) +
				strings.Repeat("switch v := g(a || b).(type) {\n}\n", 4) + "}\n",
			want: []string{"f has a cognitive complexity of 16, over 15"},
		},
		"an else costs one, whatever its depth": {
			src: "func f(a int) {\nif a > 0 {\na++\n}" + strings.Repeat(" else if a > 1 {\na++\n}", 14) + "\n}\n",
		},
		"an else if costs one inside a loop too": {
			src: "func f(a int) {\nfor range a {\nif a > 0 {\na++\n}" + strings.Repeat(" else if a > 1 {\na++\n}", 12) +
				"\n}\n}\n",
		},
		"a block under an else is nested": {
			src:  "func f(a int) {\n" + strings.Repeat("if a > 0 {\n} else {\nif a > 1 {\n}\n}\n", 4) + "}\n",
			want: []string{"f has a cognitive complexity of 16, over 15"},
		},
		"a function literal nests its body": {
			src:  "func f(a int) {\n" + strings.Repeat("g(func() {\nif a > 0 {\n}\n})\n", 8) + "}\n",
			want: []string{"f has a cognitive complexity of 16, over 15"},
		},
		"a jump to a label costs one": {
			src:  "func f() {\nl:\nfor {\n" + strings.Repeat("continue l\n", 15) + "}\n}\n",
			want: []string{"f has a cognitive complexity of 16, over 15"},
		},
		"a chain of one operator costs one, and a mixed one costs more": {
			src: "func f(a, b, c, d bool) {\n" + strings.Repeat("g((a && b) && (c && d))\n", 8) +
				strings.Repeat("g(a && b || c && d)\n", 3) + "}\n",
			want: []string{"f has a cognitive complexity of 17, over 15"},
		},
		"a complexity of twice 16 costs two points": {
			src:  "func f(a int) {\n" + strings.Repeat("if a > 0 {\n}\n", 32) + "}\n",
			want: []string{"f has a cognitive complexity of 32, over 15 (2 points)"},
		},
		"a complexity just under twice 16 costs one point": {
			src:  "func f(a int) {\n" + strings.Repeat("if a > 0 {\n}\n", 31) + "}\n",
			want: []string{"f has a cognitive complexity of 31, over 15"},
		},
		"a chain inside a call's argument costs too": {
			src:  "func f(a, b bool) {\n" + strings.Repeat("if a && g(a || b) {\nreturn\n}\n", 6) + "}\n",
			want: []string{"f has a cognitive complexity of 18, over 15"},
		},
	})
}

func TestLength(t *testing.T) {
	testCheckFile(t, map[string]checkCase{
		"a function holds at most 80 lines of code": {
			src:  "func f(a int) {\n" + strings.Repeat("a++\n", 79) + "}\n",
			want: []string{"f holds 81 lines of code, over 80"},
		},
		"a blank line and a comment are not code": {
			src: "func f(a int) {\n" + strings.Repeat("a++\n\n// A comment.\n", 78) + "}\n",
		},
		"a switch counts as its longest case": {
			src: "func f(v any, a int) {\nswitch v.(type) {\n" + strings.Repeat("case T:\na++\na--\n", 40) + "}\n}\n",
		},
		"a switch inside a case counts in full": {
			src: "func f(a int) {\nswitch a {\ncase 1:\nswitch a {\n" + strings.Repeat("case 2:\na++\n", 39) +
				"}\n}\n}\n",
			want: []string{"f holds 85 lines of code, over 80"},
		},
	})
}

func TestConditionsAndParameters(t *testing.T) {
	testCheckFile(t, map[string]checkCase{
		"a condition holds at most one && or ||": {
			src:  "func f(a, b, c bool) {\nif a && b || c {\nreturn\n}\n}\n",
			want: []string{"f has a condition with 2 of && and ||"},
		},
		"a negated condition counts too": {
			src:  "func f(a, b, c bool) {\nif !(a && b && c) {\nreturn\n}\n}\n",
			want: []string{"f has a condition with 2 of && and ||"},
		},
		"a loop has a condition too": {
			src:  "func f(a, b, c bool) {\nfor a && b || c {\n}\n}\n",
			want: []string{"f has a condition with 2 of && and ||"},
		},
		"each expression of a case is a condition": {
			src:  "func f(a, b, c bool) {\nswitch {\ncase a && b, c:\ncase a || b || c:\n}\n}\n",
			want: []string{"f has a condition with 2 of && and ||"},
		},
		"a returned expression is no condition": {
			src: "func f(a, b, c bool) bool {\nreturn a && b && c\n}\n",
		},
		"a function takes at most 4 parameters": {
			src:  "func f(a, b int, c, d string, e bool) {}\n",
			want: []string{"f takes 5 parameters, over 4"},
		},
		"ten parameters cost two points": {
			src:  "func f(a, b, c, d, e, f, g, h, i, j int) {}\n",
			want: []string{"f takes 10 parameters, over 4 (2 points)"},
		},
	})
}

func TestDuplicatesAndPassThroughs(t *testing.T) {
	testCheckFile(t, map[string]checkCase{
		"a body repeats another but for its names and literals": {
			src:  twoWithOneBody,
			want: []string{"g repeats the body of f in p.go"},
		},
		"a third copy repeats the first": {
			src:  twoWithOneBody + strings.Replace(twoWithOneBody[strings.Index(twoWithOneBody, "func g"):], "g", "h", 1),
			want: []string{"g repeats the body of f in p.go", "h repeats the body of f in p.go"},
		},
		"a body of one statement repeats nothing": {
			src: "func f() T {\nreturn T{\n" + strings.Repeat("A: 1,\n", 10) + "}\n}\n\n" +
				"func g() T {\nreturn T{\n" + strings.Repeat("A: 2,\n", 10) + "}\n}\n",
		},
		"a body of under 10 lines repeats nothing": {
			src: "func f(a int) {\n" + strings.Repeat("a++\n", 7) + "}\n\nfunc g(a int) {\n" + strings.Repeat("a++\n", 7) + "}\n",
		},
		"a function only hands its parameters on": {
			src:  "func f(a int) int {\nreturn g(a, 0)\n}\n\nfunc (t T) m(a int) {\nt.n(a)\n}\n",
			want: []string{"f only hands its parameters on to g", "m only hands its parameters on to t.n"},
		},
		"a function that drops a parameter is no pass-through": {
			src: "func f(a, b int) {\ng(a)\n}\n",
		},
		"a function that passes one parameter twice, and drops another, is no pass-through": {
			src: "func f(a, b int) {\ng(a, a)\n}\n",
		},
		"a call of a builtin or a conversion is no pass-through": {
			src: "func f(s []int) int {\nreturn len(s)\n}\n\nfunc g(b []byte) string {\nreturn string(b)\n}\n",
		},
		"a function with no parameter is no pass-through": {
			src: "func f() {\ng()\n}\n",
		},
		"a call to another package is no pass-through": {
			src: "func f(a int) {\nfmt.Print(a)\n}\n",
		},
		"a call that adds a value is no pass-through": {
			src: "func f(a int) int {\nreturn g(a, h())\n}\n\nfunc (t T) m(a int) {\nt.store.n(a)\n}\n",
		},
	})
}

func testCheckFile(t *testing.T, cases map[string]checkCase) {
	for rule, tc := range cases {
		t.Run(rule, func(t *testing.T) {
			failures, err := checkFile("p.go", []byte("package p\n\n"+tc.src), map[string]string{})
			claim.Must(t, err)

			var got []string
			for _, f := range failures {
				got = append(got, f.msg+strings.Repeat(" (2 points)", f.points-1))
			}

			if diff := claim.Diff(tc.want, got); diff != "" {
				t.Errorf("checkFile's failures differ (-want +got):\n%s", diff)
			}
		})
	}
}

func TestFailures(t *testing.T) {
	src := "package p\n\n" + nested +
		"func long(a int) {\n" + strings.Repeat("a++\n", 81) + "}\n" +
		"func cond(a, b, c bool) {\nif a && b || c {\nreturn\n}\n}\n" +
		"func params(a, b int, c, d string, e bool) {}\n" +
		twoWithOneBody +
		"func pass(a int) int {\nreturn f(a)\n}\n"
	failures, err := checkFile("p.go", []byte(src), map[string]string{})
	claim.Must(t, err)

	var shown strings.Builder
	for _, f := range failures {
		fmt.Fprintf(&shown, "%s:%d: %s\n", f.path, f.line, f.msg)
	}

	if len(failures) != 6 {
		t.Errorf("checkFile found %d failures, want one for each rule:\n%s", len(failures), &shown)
	}

	capture.Text(t, "a file that fails each rule", shown.String())
}

func TestCheckSkipsGeneratedFiles(t *testing.T) {
	five := "\n\nfunc f(a, b, c, d, e int) {}\n"
	testCheck(t, map[string]string{
		"order.go": "package order" + five,
		"query.go": "// Code generated by sqlc. DO NOT EDIT.\n\npackage order" + five,
	}, "order.go: f takes 5 parameters, over 4")
}

func TestLineDirective(t *testing.T) {
	src := "package p\n\n//line x.go:9000\nfunc f(a, b, c, d, e int) {}\n"
	failures, err := checkFile("p.go", []byte(src), map[string]string{})
	claim.Must(t, err)

	if len(failures) != 1 || failures[0].line != 4 {
		t.Errorf("checkFile = %+v; want one failure, at line 4", failures)
	}
}

func TestCheckReadsEachDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, dir := range []string{"cart", "order"} {
		claim.Must(t, os.Mkdir(dir, 0o755))
		claim.Must(t, os.WriteFile(dir+"/p.go", []byte("package p\n\nfunc f(a, b, c, d, e int) {}\n"), 0o644))
	}

	failures, err := check([]string{"cart", "order"})
	claim.Must(t, err)

	if len(failures) != 2 {
		t.Errorf("check = %+v; want a failure in each directory", failures)
	}
}

func TestCheckFindsDuplicateInAnotherFile(t *testing.T) {
	f, g, _ := strings.Cut(twoWithOneBody, "\n\n")
	testCheck(t, map[string]string{
		"a.go": "package p\n\n" + f,
		"b.go": "package p\n\n" + g,
	}, "b.go: g repeats the body of f in a.go")
}

func testCheck(t *testing.T, files map[string]string, want string) {
	t.Helper()
	t.Chdir(t.TempDir())
	for name, src := range files {
		claim.Must(t, os.WriteFile(name, []byte(src), 0o644))
	}

	failures, err := check([]string{"."})
	claim.Must(t, err)

	var got []string
	for _, f := range failures {
		got = append(got, f.path+": "+f.msg)
	}

	if !slices.Equal(got, []string{want}) {
		t.Errorf("check failed %q; want %q", got, want)
	}
}
