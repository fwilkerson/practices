package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/format"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// testFile is the root test that calls the checks every project shares.
const testFile = "style_test.go"

// testSource is testFile. Its verb takes the name of the package at the root.
const testSource = `package %s_test

import (
	"testing"

	"github.com/fwilkerson/practices/repotest"
)

// held is the score of each file under 10. Each stays until its failures are fixed.
var held = map[string]string{}

// unshown is the count of messages in each file that no capture holds. Each stays until a test shows them.
var unshown = map[string]int{}

func TestDead(t *testing.T)   { repotest.Dead(t) }
func TestGuide(t *testing.T)  { repotest.Guide(t, "docs/guide.md") }
func TestHealth(t *testing.T) { repotest.Health(t, held) }
func TestLinks(t *testing.T)  { repotest.Links(t, "README.md", "docs/practices.md") }
func TestModern(t *testing.T) { repotest.Modern(t) }
func TestNames(t *testing.T)  { repotest.Names(t, "README.md", "docs/practices.md") }
func TestParams(t *testing.T) { repotest.Params(t) }
func TestProse(t *testing.T)  { repotest.ProseAgent(t) }
func TestShown(t *testing.T)  { repotest.Shown(t, unshown) }
func TestStyle(t *testing.T)  { repotest.Style(t, "README.md", "docs/practices.md") }
`

// archFile is the root test that the project adds its own rules to.
const archFile = "arch_test.go"

// archSource is archFile. Its verb takes the name of the package at the root.
const archSource = `package %s_test

import (
	"testing"

	"github.com/fwilkerson/practices/repotest"
)

// Add a test here for each rule that the compiler skips, such as which package may import which.

// outside lists the modules that each package may import, by the package's path within this module. A new row is a
// choice to depend on that module, so a comment above it says why.
var outside = map[string][]string{}

func TestOutside(t *testing.T) { repotest.Outside(t, outside) }
`

// importsRepotest reports whether a root test imports repotest. It refuses a testFile where none does, since adopt
// would write over that file.
func (p project) importsRepotest() (bool, error) {
	files, err := p.testFiles()
	if err != nil {
		return false, err
	}

	for _, f := range files {
		if repotestName(f) != "" {
			return true, nil
		}
	}

	if files[testFile] != nil {
		return false, fmt.Errorf("%s calls no check of repotest: add them, as %s/repotest shows, or rename the file",
			testFile, module)
	}

	return false, nil
}

// packageName is the name of the package at the root. Where the root holds none, it is made from the module's path.
func (p project) packageName() (string, error) {
	if name, err := p.runGo("list", "-f", "{{.Name}}", "."); err == nil {
		return strings.TrimSpace(string(name)), nil
	}

	if name := p.unbuiltName(); name != "" {
		return name, nil
	}

	name, err := p.name()
	name = regexp.MustCompile(`[^a-z0-9]`).ReplaceAllString(strings.ToLower(name), "")
	// A package name starts with a letter, so the name of example.com/3d is root3d.
	if name == "" || name[0] <= '9' {
		name = "root" + name
	}

	return name, err
}

// printUncalled prints each check in testSource and archSource that no root test calls.
func (p project) printUncalled() error {
	files, err := p.testFiles()
	if err != nil {
		return err
	}

	called := map[string]bool{}
	for _, f := range files {
		for _, check := range calledChecks(f) {
			called[check] = true
		}
	}

	for _, check := range regexp.MustCompile(`repotest\.(\w+)`).FindAllStringSubmatch(testSource+archSource, -1) {
		if !called[check[1]] {
			fmt.Fprintf(p.out, "no root test calls repotest.%s: add it as go doc %s/repotest shows\n", check[1], module)
		}
	}

	return nil
}

// testFiles parses each test file at the root, by its name.
func (p project) testFiles() (map[string]*ast.File, error) {
	paths, err := filepath.Glob(filepath.Join(p.root, "*_test.go"))
	if err != nil {
		return nil, err
	}

	files := map[string]*ast.File{}
	for _, path := range paths {
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}

		files[filepath.Base(path)] = f
	}

	return files, nil
}

// unbuiltName is the package name in the root's files where this system builds none of them, such as a lone
// main_linux.go on a Mac. It is "" where the root holds no Go file.
func (p project) unbuiltName() string {
	everySystem := build.Default
	everySystem.UseAllFiles = true
	pkg, err := everySystem.ImportDir(p.root, 0)
	// A file of package main beside a file of another package is a script that go build ignores, such as gen.go.
	if two, ok := errors.AsType[*build.MultiplePackageError](err); ok && pkg.Name == "main" {
		return two.Packages[1]
	}

	return pkg.Name
}

func (p project) writeRootTests() error {
	pkg, err := p.packageName()
	if err != nil {
		return err
	}

	files, err := p.testFiles()
	if err != nil {
		return err
	}

	var taken []string
	for _, f := range files {
		if f.Name.Name == pkg+"_test" {
			taken = append(taken, declared(f)...)
		}
	}

	style, err := renameTaken(fmt.Appendf(nil, testSource, pkg), taken)
	if err != nil {
		return err
	}

	arch, err := renameTaken(fmt.Appendf(nil, archSource, pkg), taken)
	if err != nil {
		return err
	}

	if err := p.write(testFile, style); err != nil {
		return err
	}

	return p.writeIfAbsent(archFile, arch)
}

// calledChecks returns the checks of repotest that f calls, such as Dead.
func calledChecks(f *ast.File) []string {
	repotest := repotestName(f)
	if repotest == "" {
		return nil
	}

	var checks []string
	for n := range ast.Preorder(f) {
		if call, ok := n.(*ast.CallExpr); ok {
			if check, ok := strings.CutPrefix(types.ExprString(call.Fun), repotest+"."); ok {
				checks = append(checks, check)
			}
		}
	}

	return checks
}

// declared returns the names that f declares at its top level, without its methods.
func declared(f *ast.File) []string {
	var names []string
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				names = append(names, d.Name.Name)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					names = append(names, s.Name.Name)
				case *ast.ValueSpec:
					for _, n := range s.Names {
						names = append(names, n.Name)
					}
				}
			}
		}
	}

	return names
}

// renameTaken adds a 2 to each name that src declares and taken holds, so TestLinks becomes TestLinks2.
func renameTaken(src []byte, taken []string) ([]byte, error) {
	f, err := parser.ParseFile(token.NewFileSet(), "", src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}

	for _, name := range declared(f) {
		free := name
		for slices.Contains(taken, free) {
			free += "2"
		}

		src = regexp.MustCompile(`\b`+name+`\b`).ReplaceAll(src, []byte(free))
	}

	// A longer name moves the columns that gofmt lines up.
	return format.Source(src)
}

// repotestName is the name that f calls repotest by, such as rt after import rt ".../repotest". It is "" where f does
// not import repotest.
func repotestName(f *ast.File) string {
	for _, imp := range f.Imports {
		if imp.Path.Value != `"`+module+`/repotest"` {
			continue
		}

		if imp.Name != nil {
			return imp.Name.Name
		}

		return "repotest"
	}

	return ""
}
