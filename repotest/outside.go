package repotest

import (
	"bytes"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/claim"
)

// packageLine is the go list format of one package: its module, its path, its imports, then those of its tests.
const packageLine = `{{.Module.Path}}|{{.ImportPath}}|{{join .Imports " "}}|{{join .TestImports " "}} ` +
	`{{join .XTestImports " "}}`

// Outside fails t on a package that imports a module which outside does not list for it. A key of outside is the path
// of a package within the module, such as "internal/feed", or "." for the root. Its value lists the paths of modules,
// or of packages in them. Outside reads the imports of tests too. The standard library needs no row, and neither does
// a test that imports the practices module. Outside reads only the files that go builds on the system that runs t. Its
// message names the fix.
func Outside(t testing.TB, outside map[string][]string) {
	t.Helper()
	problems, err := unlisted(".", outside)
	claim.Must(t, err)

	for _, p := range problems {
		t.Error(p)
	}
}

// foreign returns each of imports, split at spaces, that is not in free and in none of the modules listed.
func foreign(imports string, free, listed []string) []string {
	return slices.DeleteFunc(strings.Fields(imports), func(imp string) bool {
		return slices.Contains(free, imp) || slices.ContainsFunc(listed, func(mod string) bool {
			return imp == mod || strings.HasPrefix(imp, mod+"/")
		})
	})
}

// goList returns what go list prints to its standard output for args, in the module at root.
func goList(root string, args ...string) (string, error) {
	var out, failed bytes.Buffer
	cmd := exec.Command("go", append([]string{"list"}, args...)...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = root, &out, &failed
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("go list: %w\n%s", err, &failed)
	}

	return out.String(), nil
}

// unlisted returns a problem for each import in the module at root that Outside reports.
func unlisted(root string, outside map[string][]string) ([]string, error) {
	std, err := goList(root, "std")
	if err != nil {
		return nil, err
	}

	packages, err := goList(root, "-f", packageLine, "./...")
	if err != nil {
		return nil, err
	}

	// cgo's C is no package that go list names.
	free := append(strings.Fields(std), "C")
	var problems []string
	for line := range strings.Lines(packages) {
		parts := strings.Split(strings.TrimSpace(line), "|")
		module, pkg := parts[0], "."
		if within, ok := strings.CutPrefix(parts[1], module+"/"); ok {
			pkg = within
		}

		listed := append([]string{module}, outside[pkg]...)
		tests := append([]string{"github.com/fwilkerson/practices"}, listed...)
		found := slices.Concat(foreign(parts[2], free, listed), foreign(parts[3], free, tests))
		slices.Sort(found)
		for _, imp := range slices.Compact(found) {
			problems = append(problems, fmt.Sprintf("%s imports %s: use the standard library, or list the module for "+
				"%q in outside, with the reason in a comment above it.", parts[1], imp, pkg))
		}
	}

	return problems, nil
}
