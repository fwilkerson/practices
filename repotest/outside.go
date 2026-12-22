package repotest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/fwilkerson/practices/claim"
)

const practicesModule = "github.com/fwilkerson/practices"

// goPackage is what go list -json prints for a package.
type goPackage struct {
	ImportPath string
	Module     struct{ Path string }

	Imports, TestImports, XTestImports []string
}

// Outside fails t when a package imports a module that you have not listed for it. So nobody adds a dependency
// without a row that a reviewer sees. outside maps a package to the modules it may import:
//
//	var outside = map[string][]string{
//		// The standard library has no WebSocket.
//		"internal/feed": {"github.com/coder/websocket"},
//	}
//
// A key is the package's path within your module, or "." for the root package. The imports of a package's tests count
// too. The standard library needs no row, and neither does a test that imports the practices module.
//
// Outside reads only the files that go builds on the current system. It misses an import in feed_windows.go when the
// test runs on a Mac.
func Outside(t testing.TB, outside map[string][]string) {
	t.Helper()
	std, err := goList("std")
	claim.Must(t, err)

	packages, err := goList("./...")
	claim.Must(t, err)

	// go list std leaves out C, which cgo provides.
	free := []string{"C"}
	for _, p := range std {
		free = append(free, p.ImportPath)
	}

	for _, p := range packages {
		key := "."
		if within, ok := strings.CutPrefix(p.ImportPath, p.Module.Path+"/"); ok {
			key = within
		}

		allowed := append([]string{p.Module.Path}, outside[key]...)
		inTests := append([]string{practicesModule}, allowed...)
		found := slices.Concat(
			notIn(allowed, p.Imports), notIn(inTests, p.TestImports), notIn(inTests, p.XTestImports))
		slices.Sort(found)
		for _, imp := range slices.Compact(found) {
			if !slices.Contains(free, imp) {
				t.Errorf("%s imports %s: use the standard library, or list the module for %q in outside, with the "+
					"reason in a comment above it.", p.ImportPath, imp, key)
			}
		}
	}
}

func goList(pattern string) ([]goPackage, error) {
	var out, failed bytes.Buffer
	cmd := exec.Command("go", "list", "-json=ImportPath,Module,Imports,TestImports,XTestImports", pattern)
	cmd.Stdout, cmd.Stderr = &out, &failed
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list: %w\n%s", err, &failed)
	}

	var packages []goPackage
	for dec := json.NewDecoder(&out); dec.More(); {
		var p goPackage
		if err := dec.Decode(&p); err != nil {
			return nil, fmt.Errorf("go list: %w", err)
		}

		packages = append(packages, p)
	}

	return packages, nil
}

// notIn returns the imports that are in none of modules.
func notIn(modules, imports []string) []string {
	var found []string
	for _, imp := range imports {
		holdsImport := func(mod string) bool { return imp == mod || strings.HasPrefix(imp, mod+"/") }
		if !slices.ContainsFunc(modules, holdsImport) {
			found = append(found, imp)
		}
	}

	return found
}
