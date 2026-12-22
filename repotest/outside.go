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
// without a row that a reviewer sees. outside maps a package to the modules it may import, or to packages of them:
//
//	var outside = map[string][]string{
//		// The standard library has no WebSocket.
//		"internal/feed": {"github.com/coder/websocket"},
//		// Only httpproxy, and the packages below it.
//		"internal/proxy": {"golang.org/x/net/http/httpproxy"},
//	}
//
// A key is the package's path within your module, or "." for the root package. The imports of a package's tests count
// too. The standard library needs no row, and neither does a test that imports the practices module.
//
// Outside reads only the files that go builds on the current system. It misses an import in feed_windows.go when the
// test runs on a Mac.
func Outside(t testing.TB, outside map[string][]string) {
	t.Helper()
	packages, err := goList("./...")
	claim.Must(t, err)

	deps, err := goList("-deps", "-test", "./...")
	claim.Must(t, err)

	// go list names no module for a package of the standard library. It leaves out C, which cgo provides.
	modules := map[string]string{}
	for _, p := range deps {
		// Go may build a package again for a test, as "example.com/log [example.com/shop.test]".
		path, _, _ := strings.Cut(p.ImportPath, " ")
		modules[path] = p.Module.Path
	}

	for _, p := range packages {
		key := "."
		if within, ok := strings.CutPrefix(p.ImportPath, p.Module.Path+"/"); ok {
			key = within
		}

		allowed := append([]string{"", p.Module.Path}, outside[key]...)
		inTests := append([]string{practicesModule}, allowed...)
		found := slices.Concat(notIn(allowed, p.Imports, modules), notIn(inTests, p.TestImports, modules),
			notIn(inTests, p.XTestImports, modules))
		slices.Sort(found)
		for _, imp := range slices.Compact(found) {
			t.Errorf("%s imports %s: use the standard library, or list the module for %q in outside, with the "+
				"reason in a comment above it.", p.ImportPath, imp, key)
		}
	}
}

func goList(args ...string) ([]goPackage, error) {
	var out, failed bytes.Buffer
	args = append([]string{"list", "-json=ImportPath,Module,Imports,TestImports,XTestImports"}, args...)
	cmd := exec.Command("go", args...)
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

// notIn returns the imports that no row of allowed covers. A row is a module, or a package within one, which covers the
// packages below it too. modules maps each package to its module.
func notIn(allowed, imports []string, modules map[string]string) []string {
	var found []string
	for _, imp := range imports {
		covers := func(row string) bool {
			inModule := strings.HasPrefix(row, modules[imp]+"/")
			return row == modules[imp] || inModule && strings.HasPrefix(imp+"/", row+"/")
		}
		if !slices.ContainsFunc(allowed, covers) {
			found = append(found, imp)
		}
	}

	return found
}
