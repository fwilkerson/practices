package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/claim"
)

// TestAdopt adopts this checkout in a scratch module, whose root test must then pass. A second run writes nothing.
func TestAdopt(t *testing.T) {
	t.Parallel()
	root := scratch(t, map[string]string{"main.go": "package main\n\nfunc main() {}\n"})
	want := "wrote style_test.go\nwrote README.md\nwrote docs/guide.md\nwrote .claude/settings.json\n" + last
	if diff := claim.Diff(want, adopt(t, root)); diff != "" {
		t.Errorf("the first run's output differs (-want +got):\n%s", diff)
	}

	test := exec.Command("go", "test", ".")
	test.Dir = root
	if out, err := test.CombinedOutput(); err != nil {
		t.Errorf("go test .: %v\n%s", err, out)
	}

	if diff := claim.Diff(last, adopt(t, root)); diff != "" {
		t.Errorf("the second run's output differs (-want +got):\n%s", diff)
	}
}

// last is the line that each run ends with.
const last = "run go test . at the root, and fix what it finds\n"

// TestAdoptKeeps runs adopt on a module that holds some of what it writes, by its owner's choice.
func TestAdoptKeeps(t *testing.T) {
	t.Parallel()
	const own = "cd x && go tool agentcheck -- 'go tool layout'"
	kept := map[string]string{
		"README.md":     "# Shop\n\nOurs.\n",
		"rules_test.go": "package shop_test\n\nimport _ \"" + module + "/repotest\"\n",
	}
	root := scratch(t, kept)
	write(t, root, ".claude/settings.json",
		`{"model": "opus", "hooks": {"Stop": [{"hooks": [{"command": "`+own+`"}]}]}}`)

	want := "wrote docs/guide.md\nwrote .claude/settings.json\n" + last
	if diff := claim.Diff(want, adopt(t, root)); diff != "" {
		t.Errorf("the output differs (-want +got):\n%s", diff)
	}

	for name, body := range kept {
		if diff := claim.Diff(body, read(t, root, name)); diff != "" {
			t.Errorf("%s changed (-want +got):\n%s", name, diff)
		}
	}

	settings := read(t, root, ".claude/settings.json")
	if !claim.Holds(strings.Contains(settings, `"model": "opus"`), strings.Contains(settings, own),
		strings.Count(settings, "go tool agentcheck") == 4) {
		t.Errorf("settings = %s; want the model, the project's own Stop entry, and 3 entries added", settings)
	}
}

// TestAdoptRefuses holds that a refusal comes before the first write.
func TestAdoptRefuses(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		files map[string]string
		want  string
	}{
		"no module": {want: "run it at the root of a Go module"},
		"another root test": {
			files: map[string]string{"go.mod": "module shop\n", "style_test.go": "package shop\n"},
			want:  "style_test.go calls no check",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			for file, body := range tc.files {
				write(t, root, file, body)
			}

			var out strings.Builder
			err := project{root: root, out: &out}.adopt()
			if got := fmt.Sprint(err); !strings.Contains(got, tc.want) {
				t.Errorf("adopt = %s, want %q", got, tc.want)
			}

			if out.Len() > 0 {
				t.Errorf("adopt printed %q, want nothing written", &out)
			}
		})
	}
}

// TestPackageName names the root test's package where the root holds no Go file.
func TestPackageName(t *testing.T) {
	t.Parallel()
	for mod, want := range map[string]string{
		"example.com/shop":       "shop",
		"example.com/my-Shop/v2": "myshop",
		"example.com/3d":         "root3d",
	} {
		root := t.TempDir()
		write(t, root, "go.mod", "module "+mod+"\n")
		got, err := project{root: root}.packageName()
		claim.Must(t, err)

		if got != want {
			t.Errorf("packageName of %s = %s, want %s", mod, got, want)
		}
	}
}

// adopt runs adopt at root, and returns what it printed.
func adopt(t *testing.T, root string) string {
	t.Helper()

	var out strings.Builder
	claim.Must(t, project{root: root, out: &out}.adopt())
	return out.String()
}

// scratch is a module of files that takes this module from the checkout under test.
func scratch(t *testing.T, files map[string]string) string {
	t.Helper()
	checkout, err := filepath.Abs("../..")
	claim.Must(t, err)

	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/shop\n\ngo 1.27.2\n\nrequire "+module+" v0.0.0\n\nreplace "+module+
		" => "+checkout+"\n")
	for name, body := range files {
		write(t, root, name, body)
	}

	return root
}

// write writes body to the file at name under root, and makes the directories above it.
func write(t *testing.T, root, name, body string) {
	t.Helper()
	name = filepath.Join(root, name)
	claim.Must(t, os.MkdirAll(filepath.Dir(name), 0o755))
	claim.Must(t, os.WriteFile(name, []byte(body), 0o644))
}

// read returns the file at name under root.
func read(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	claim.Must(t, err)
	return string(data)
}
