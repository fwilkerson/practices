package main

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/capture"
	"github.com/fwilkerson/practices/claim"
)

// last is the line that each run ends with.
const last = "run go test . at the root, and fix what it finds\n"

// TestAdopt adopts this checkout in a scratch module, whose root test must then pass. A second run writes nothing.
func TestAdopt(t *testing.T) {
	t.Parallel()
	root := scratch(t, map[string]string{"main.go": "package main\n\nfunc main() {}\n"})
	want := "wrote style_test.go\nwrote arch_test.go\nwrote README.md\nwrote docs/practices.md\n" +
		"wrote docs/guide.md\nwrote CLAUDE.md\n" + last
	first := adopt(t, root)
	if diff := claim.Diff(want, first); diff != "" {
		t.Errorf("the first run's output differs (-want +got):\n%s", diff)
	}

	capture.Text(t, "a first run in a new module", "$ go run "+module+"/cmd/adopt@latest\n"+first)

	body := read(t, root, "CLAUDE.md")
	if !claim.Holds(strings.HasPrefix(body, "# shop\n"), strings.Contains(body, "\nRead [docs/guide.md]")) {
		t.Errorf("CLAUDE.md = %s; want the module's name, and a line that has agents read the guide", body)
	}

	passes(t, root)
	second := adopt(t, root)
	if diff := claim.Diff(last, second); diff != "" {
		t.Errorf("the second run's output differs (-want +got):\n%s", diff)
	}

	capture.Text(t, "a second run, with nothing behind", "$ go run -mod=mod "+module+"/cmd/adopt\n"+second)
}

// TestAdoptArch adopts a module with an arch_test.go of its own, which adopt leaves as it is. The module also holds a
// test file that go test ignores, and that does not parse.
func TestAdoptArch(t *testing.T) {
	t.Parallel()
	const own = "package main\n"
	root := scratch(t, map[string]string{
		"main.go": "package main\n\nfunc main() {}\n", archFile: own, ".#arch_test.go": "an editor's lock, not Go",
	})
	out := adopt(t, root)
	got := read(t, root, archFile)
	if !claim.Holds(got == own, strings.Contains(out, "no root test calls repotest.Outside: ")) {
		t.Errorf("adopt left arch_test.go as %q, and said:\n%s\nwant it kept, and TestOutside named", got, out)
	}
}

// TestAdoptKeeps runs adopt on a module that holds some of what it writes, by its owner's choice.
func TestAdoptKeeps(t *testing.T) {
	t.Parallel()
	kept := map[string]string{
		"CLAUDE.md":         "# Shop\n\nOurs.\n",
		"README.md":         "# Shop\n\nOurs.\n",
		"docs/practices.md": "# Practices\n\nOurs.\n",
		"rules_test.go": strings.ReplaceAll(fmt.Sprintf(testSource, "shop"),
			"func TestModern(t *testing.T) { repotest.Modern(t) }\n", ""),
	}
	root := scratch(t, kept)
	want := "wrote docs/guide.md\n" +
		"tell agents in CLAUDE.md to read docs/guide.md before they write Go code\n" +
		"no root test calls repotest.Modern: add it as go doc " + module + "/repotest shows\n" +
		"no root test calls repotest.Outside: add it as go doc " + module + "/repotest shows\n" +
		last
	out := adopt(t, root)
	if diff := claim.Diff(want, out); diff != "" {
		t.Errorf("the output differs (-want +got):\n%s", diff)
	}

	capture.Text(t, "a module with files of its own", "$ go run -mod=mod "+module+"/cmd/adopt\n"+out)

	if mod := read(t, root, "go.mod"); !strings.Contains(mod, module+" v0.0.0\n") {
		t.Errorf("go.mod = %s; want it to keep the version of %s it required", mod, module)
	}

	for name, body := range kept {
		if diff := claim.Diff(body, read(t, root, name)); diff != "" {
			t.Errorf("%s changed (-want +got):\n%s", name, diff)
		}
	}
}

// TestAdoptNames adopts a module whose own root test declares names that adopt's root tests use. The root tests must
// then compile and pass, and call each check.
func TestAdoptNames(t *testing.T) {
	t.Parallel()
	root := scratch(t, map[string]string{
		"main.go": "package main\n\nfunc main() {}\n",
		"own_test.go": "package main_test\n\nimport \"testing\"\n\nconst held, TestLinks2 = 1, 2\n\n" +
			"func TestLinks(t *testing.T) { t.Log(held, TestLinks2) }\n\nfunc TestOutside(t *testing.T) { t.Log() }\n",
	})
	if out := adopt(t, root); strings.Contains(out, "no root test calls") {
		t.Errorf("adopt said:\n%s\nwant a root test for each check", out)
	}

	passes(t, root)
}

// TestAdoptRefuses holds that a refusal, or a go command that fails, leaves each file as it was.
func TestAdoptRefuses(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		files map[string]string
		want  string
	}{
		"no module": {want: "run it at the root of a Go module"},
		"a guide of the project's own": {
			files: map[string]string{"go.mod": "module shop\n", "docs/guide.md": "# User guide\n"},
			want:  "docs/guide.md is the project's own",
		},
		"a CLAUDE.md that is a directory": {
			files: map[string]string{"go.mod": "module shop\n", "CLAUDE.md/notes": ""},
			want:  "CLAUDE.md: ",
		},
		"a module that go cannot load": {
			files: map[string]string{"go.mod": scratchMod(t) + "replace example.com/gone => ./gone\n",
				"shop.go": "package shop\n\nimport _ \"example.com/gone\"\n"},
			want: "go mod tidy: ",
		},
		"a go.mod that requires another version": {
			files: map[string]string{"go.mod": "module shop\n\nrequire " + module + " v0.7.0\n"},
			want:  "requires " + module + " v0.7.0, and this adopt is of v0.9.0: run go run -mod=mod ",
		},
		"hooks of a command that is gone": {
			files: map[string]string{"go.mod": "module shop\n",
				".claude/settings.json": `{"hooks": {"Stop": [{"hooks": [{"command": "go tool agentcheck"}]}]}}`},
			want: ".claude/settings.json has hooks that run go tool agentcheck",
		},
		"another root test": {
			files: map[string]string{"go.mod": "module shop\n", "style_test.go": "package shop\n"},
			want:  "style_test.go is the project's own",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			for file, body := range tc.files {
				write(t, root, file, body)
			}

			var out strings.Builder
			err := project{root: root, out: &out, version: "v0.9.0"}.adopt()
			got := fmt.Sprint(err)
			if !strings.Contains(got, tc.want) {
				t.Errorf("adopt = %s, want %q", got, tc.want)
			}

			capture.Text(t, "a refusal", "adopt: "+strings.ReplaceAll(got, root+string(filepath.Separator), ""))

			if left := files(t, root); !maps.Equal(left, tc.files) {
				t.Errorf("the files differ (-want +got):\n%s", claim.Diff(tc.files, left))
			}
		})
	}
}

// TestAdoptUpgrade adopts a module whose go.mod holds the tool lines that an older adopt or README had it add. go mod
// tidy fails on a line for a command that is gone.
func TestAdoptUpgrade(t *testing.T) {
	t.Parallel()
	root := scratch(t, map[string]string{"main.go": "package main\n\nfunc main() {}\n"})
	const own = module + "/cmd/adopt"
	tools := "\ntool (\n\t" + own + "\n"
	for _, gone := range []string{"agentcheck", "inspect", "prose"} {
		tools += "\t" + module + "/cmd/" + gone + "\n"
	}

	write(t, root, "go.mod", scratchMod(t)+tools+")\n")
	adopt(t, root)

	want := append([]string{own}, toolPaths...)
	got := strings.Fields(read(t, root, "go.mod"))
	for _, tool := range want {
		if !slices.Contains(got, tool) {
			t.Errorf("go.mod has no tool line for %s", tool)
		}
	}

	for _, tool := range got {
		if strings.HasPrefix(tool, module+"/cmd/") && !slices.Contains(want, tool) {
			t.Errorf("go.mod kept the tool line for %s, which is gone", tool)
		}
	}
}

// TestAdoptVendor adopts a module that vendors, whose root test must then pass.
func TestAdoptVendor(t *testing.T) {
	t.Parallel()
	root := scratch(t, map[string]string{"main.go": "package main\n\nfunc main() {}\n", "vendor/modules.txt": ""})
	adopt(t, root)
	passes(t, root)
}

// TestCalls reads root tests whose comments and strings hold what would be an import and a call in code.
func TestCalls(t *testing.T) {
	t.Parallel()
	const imports = "import \"" + module + "/repotest\"\n\n"
	for name, tc := range map[string]struct {
		src            string
		imported, dead bool
	}{
		"a call": {imports + "func TestDead(t *testing.T) { repotest.Dead(t) }\n", true, true},
		"a renamed import": {"import rt \"" + module + "/repotest\"\n\nfunc TestDead(t *testing.T) { rt.Dead(t) }\n",
			true, true},
		"a commented-out call": {imports + "// func TestDead(t *testing.T) { repotest.Dead(t) }\n", true, false},
		"a call in a string":   {imports + "const s = \"repotest.Dead(t)\"\n", true, false},
		"a commented-out file": {"/*\n" + imports + "func TestDead(t *testing.T) { repotest.Dead(t) }\n*/\n", false, false},
	} {
		root := t.TempDir()
		write(t, root, "rules_test.go", "package shop\n\n"+tc.src)
		var out strings.Builder
		p := project{root: root, out: &out}
		imported, err := p.importsRepotest()
		claim.Must(t, err)
		claim.Must(t, p.printUncalled())

		dead := !strings.Contains(out.String(), "no root test calls repotest.Dead: ")
		if !claim.Holds(imported == tc.imported, dead == tc.dead) {
			t.Errorf("%s: importsRepotest = %t, and Dead is called = %t; want %t and %t", name,
				imported, dead, tc.imported, tc.dead)
		}
	}
}

// TestCommand runs the command with an argument, then in a directory with no go.mod, as its user may.
func TestCommand(t *testing.T) {
	t.Parallel()
	bin := filepath.Join(t.TempDir(), "adopt")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	for _, tc := range []struct {
		state string
		args  []string
	}{{"an argument", []string{"x"}}, {"a directory with no go.mod", nil}} {
		cmd := exec.Command(bin, tc.args...)
		cmd.Dir = t.TempDir()
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Errorf("adopt %s exited 0, want a refusal", tc.args)
		}

		capture.Text(t, tc.state, strings.TrimSpace("$ adopt "+strings.Join(tc.args, " "))+"\n"+string(out))
	}
}

// TestGoneHook holds that only a hook that runs go tool agentcheck stops adopt, and not a permission to run it.
func TestGoneHook(t *testing.T) {
	t.Parallel()
	const permission = `{"permissions": {"allow": ["Bash(go tool agentcheck:*)"]}`
	for settings, refused := range map[string]bool{
		permission + `}`: false,
		permission + `, "hooks": {"Stop": [{"hooks": [{"type": "command", "command": "go vet"}]}]}}`:          false,
		`{"hooks": {"Stop": [{"hooks": [{"command": "cd \"$CLAUDE_PROJECT_DIR\" && go tool agentcheck"}]}]}}`: true,
	} {
		root := t.TempDir()
		write(t, root, ".claude/settings.json", settings)
		if err := (project{root: root}).refuseGoneHook(); (err != nil) != refused {
			t.Errorf("refuseGoneHook = %v for %s; want a refusal: %t", err, settings, refused)
		}
	}
}

// TestOtherVersion holds which go.mod an adopt of v0.9.0 goes ahead with. It refuses a replace line for a version that
// go.mod does not require. TestAdoptRefuses holds the plain refusal.
func TestOtherVersion(t *testing.T) {
	t.Parallel()
	for name, mod := range map[string]string{
		"none of this module": "module shop\n",
		"adopt's own version": "module shop\n\nrequire " + module + " v0.9.0\n",
		"a replaced module":   scratchMod(t),
	} {
		root := t.TempDir()
		write(t, root, "go.mod", mod)
		if err := (project{root: root, version: "v0.9.0"}).refuseOtherVersion(); err != nil {
			t.Errorf("a go.mod that requires %s: %v, want no refusal", name, err)
		}
	}

	root := t.TempDir()
	write(t, root, "go.mod", "module shop\n\nrequire "+module+" v0.7.0\n\nreplace "+module+" v0.5.0 => ./practices\n")
	if err := (project{root: root, version: "v0.9.0"}).refuseOtherVersion(); err == nil {
		t.Error("a go.mod that requires v0.7.0 and replaces only v0.5.0: no error, want a refusal")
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

// TestPackageNameUnbuilt names the root test's package where this system builds none of the root's files.
func TestPackageNameUnbuilt(t *testing.T) {
	t.Parallel()
	const script = "//go:build ignore\n\npackage main\n"
	for want, files := range map[string]map[string]string{
		"main":  {"main_plan9.go": "package main\n"},
		"store": {"gen.go": script, "store_plan9.go": "package store\n"},
		"till":  {"till_plan9.go": "package till\n", "zgen.go": script},
		"cart":  {"cart_plan9_test.go": "package cart_test\n"},
	} {
		root := t.TempDir()
		write(t, root, "go.mod", "module example.com/shop\n")
		for name, body := range files {
			write(t, root, name, body)
		}

		got, err := project{root: root}.packageName()
		claim.Must(t, err)

		if got != want {
			t.Errorf("packageName = %s, want %s", got, want)
		}
	}
}

// TestWorkspace reads a module of a go.work workspace whose other module requires this one.
func TestWorkspace(t *testing.T) {
	t.Parallel()
	work := t.TempDir()
	write(t, work, "go.work", "go 1.27.2\n\nuse (\n\t./alpha\n\t./beta\n)\n")
	write(t, work, "alpha/go.mod", scratchMod(t))
	write(t, work, "beta/go.mod", "module example.com/beta\n\ngo 1.27.2\n")

	beta := project{root: filepath.Join(work, "beta")}
	name, err := beta.name()
	if err != nil || name != "beta" {
		t.Errorf("name = %s, %v; want beta", name, err)
	}

	if version, err := beta.requiredVersion(); err != nil || version != "" {
		t.Errorf("requiredVersion = %s, %v for a module whose workspace alone requires this one", version, err)
	}
}

// adopt runs adopt at root, and returns what it printed.
func adopt(t *testing.T, root string) string {
	t.Helper()

	var out strings.Builder
	claim.Must(t, project{root: root, out: &out}.adopt())
	return out.String()
}

// files returns what each file under root holds, by its path from root.
func files(t *testing.T, root string) map[string]string {
	t.Helper()
	held := map[string]string{}
	claim.Must(t, fs.WalkDir(os.DirFS(root), ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			held[name] = read(t, root, name)
		}

		return err
	}))

	return held
}

// passes fails t unless go test passes at root.
func passes(t *testing.T, root string) {
	t.Helper()
	test := exec.Command("go", "test", ".")
	test.Dir = root
	if out, err := test.CombinedOutput(); err != nil {
		t.Errorf("go test .: %v\n%s", err, out)
	}
}

// read returns the file at name under root.
func read(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	claim.Must(t, err)
	return string(data)
}

// scratch is a module of files that takes this module from the checkout under test.
func scratch(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, "go.mod", scratchMod(t))
	for name, body := range files {
		write(t, root, name, body)
	}

	return root
}

// scratchMod is the go.mod of a module that takes this one from the checkout under test.
func scratchMod(t *testing.T) string {
	t.Helper()
	checkout, err := filepath.Abs("../..")
	claim.Must(t, err)
	return "module example.com/shop\n\ngo 1.27.2\n\nrequire " + module + " v0.0.0\n\nreplace " + module + " => " +
		checkout + "\n"
}

// write writes body to the file at name under root, and makes the directories above it.
func write(t *testing.T, root, name, body string) {
	t.Helper()
	name = filepath.Join(root, name)
	claim.Must(t, os.MkdirAll(filepath.Dir(name), 0o755))
	claim.Must(t, os.WriteFile(name, []byte(body), 0o644))
}
