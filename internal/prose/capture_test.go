package prose

import (
	"path/filepath"
	"testing"

	"golang.org/x/mod/module"
)

// TestCaptureFile holds that go get takes the capture of a test of any name. It refuses a module that holds a file
// whose name has a character such as a quote.
func TestCaptureFile(t *testing.T) {
	for test, want := range map[string]string{
		"TestRefund":                             "testdata/shown/TestRefund.txtar",
		"TestAdopt/a_guide_of_the_project's_own": "testdata/shown/TestAdopt/a_guide_of_the_project_s_own.txtar",
		`TestSay/"hi"_to_<you>?`:                 "testdata/shown/TestSay/-_hi__to__you__.txtar",
		"TestEnds./a:b|c*d;e\\x00`f":             "testdata/shown/TestEnds_/a_b_c_d_e_x00_f.txtar",
		"TestInit/.kiln/kiln.json":               "testdata/shown/TestInit/-.kiln/kiln.json.txtar",
		"TestInit/a_file_under_.kiln/":           "testdata/shown/TestInit/a_file_under_.kiln/-.txtar",
		"TestInit/_given":                        "testdata/shown/TestInit/-_given.txtar",
		"TestCafé/a—b":                           "testdata/shown/TestCafé/a_b.txtar",
	} {
		got := filepath.ToSlash(CaptureFile(test))
		if err := module.CheckFilePath(got); err != nil || got != want {
			t.Errorf("CaptureFile(%q) = %q, which go get takes: %v; want %q", test, got, err == nil, want)
		}
	}
}
