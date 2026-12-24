// Command uncomment deletes the comments of Go packages, in their tests too. The first rework of a package then writes
// each comment anew from the code. Give it the packages' directories:
//
//	go run .kiln/monitors/rework/lib/uncomment.go guest internal/feed
//
// It keeps each comment that the go command reads. Those are a directive such as //go:embed, the Output of an Example,
// and the C code above import "C". It skips a generated file.
package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

var (
	directive = regexp.MustCompile(`^//(line |extern |export |[a-z0-9]+:[a-z0-9]|nolint)`)
	output    = regexp.MustCompile(`(?i)^\s*(unordered )?output:`)
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("uncomment: ")
	if len(os.Args) < 2 {
		log.Fatal("name the directory of each package to delete the comments of, such as guest")
	}

	for _, dir := range os.Args[1:] {
		// The go command ignores a file whose name starts with . or _, such as an editor's lock.
		paths, err := filepath.Glob(filepath.Join(dir, "[^._]*.go"))
		if err != nil {
			log.Fatal(err)
		}

		if len(paths) == 0 {
			log.Fatalf("%s holds no Go file", dir)
		}

		for _, path := range paths {
			if err := uncomment(path); err != nil {
				log.Fatal(err)
			}
		}
	}
}

// cut deletes src[start:end], and the whole line where nothing else is on it.
func cut(src []byte, start, end int) []byte {
	line := bytes.LastIndexByte(src[:start], '\n') + 1
	if len(bytes.TrimSpace(src[line:start])) == 0 && bytes.HasPrefix(src[end:], []byte("\n")) {
		return append(src[:line:line], src[end+1:]...)
	}

	// The space keeps the words apart in "return/* the total */sum".
	return append(append(src[:start:start], ' '), src[end:]...)
}

func uncomment(path string) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return err
	}

	if ast.IsGenerated(f) {
		fmt.Println(path + ": skipped, since it is generated")
		return nil
	}

	file := fset.File(f.FileStart)
	comments := unread(f, func(g *ast.CommentGroup) bool {
		return bytes.HasPrefix(src[file.Offset(g.End()):], []byte("\nimport \"C\""))
	})

	// From the last to the first, so the offsets of the comments still to delete stay right.
	for _, c := range slices.Backward(comments) {
		src = cut(src, file.Offset(c.Pos()), file.Offset(c.End()))
	}

	src, err = format.Source(src)
	if err != nil {
		return fmt.Errorf("%s, without its comments: %w", path, err)
	}

	fmt.Printf("%s: deleted %d\n", path, len(comments))

	return os.WriteFile(path, src, 0o644)
}

// unread returns the comments that the go command does not read. isC reports whether a group is the C code of cgo.
func unread(f *ast.File, isC func(*ast.CommentGroup) bool) []*ast.Comment {
	var comments []*ast.Comment
	for _, group := range f.Comments {
		if isC(group) || output.MatchString(group.Text()) {
			continue
		}

		for _, c := range group.List {
			if !directive.MatchString(c.Text) {
				comments = append(comments, c)
			}
		}
	}

	return comments
}
