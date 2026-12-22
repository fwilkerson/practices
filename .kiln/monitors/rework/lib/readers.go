// This script says whether a package's docs are good enough to land. Run it at the module's root:
//
//	go run .kiln/monitors/rework/lib/readers.go internal/style
//
// It starts three new readers, the agent of .claude/agents/reader.md, and fails if two of them grade one sentence
// "wrong". It runs once. A reader of a long page always finds something, so a loop that waits for an empty list would
// not end. Of 54 readers on six docs, none gave an empty list. A "wrong" that only one of three gave did not come back
// in nine more.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

const readers, agree = 3, 2

// wrongLine matches: wrong: "Pass the key." => Which key?
var wrongLine = regexp.MustCompile(`(?im)^\W*wrong\W+"(.+)"\s*=>\s*(.*)$`)

type flagged struct {
	quote     string
	questions map[int]string // By reader, since one reader may quote a sentence twice.
}

func main() {
	log.SetFlags(0)
	log.SetPrefix("readers: ")
	if len(os.Args) != 2 {
		log.Fatal("name one package directory, such as internal/style")
	}

	replies, err := ask(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}

	failed := false
	for _, f := range group(replies) {
		if len(f.questions) >= agree {
			failed = true
			fmt.Printf("%d of %d readers would write a call wrong after %q\n", len(f.questions), readers, f.quote)
			for _, q := range f.questions {
				fmt.Printf("\t%s\n", q)
			}
		}
	}

	if failed {
		os.Exit(1)
	}
}

func ask(pkg string) ([]string, error) {
	doc, err := exec.Command("go", "doc", "-all", "./"+filepath.ToSlash(pkg)).Output()
	if err != nil {
		return nil, fmt.Errorf("go doc -all ./%s: %w", pkg, err)
	}

	dir, err := os.MkdirTemp("", "readers-")
	if err != nil {
		return nil, err
	}

	defer func() { _ = os.RemoveAll(dir) }()
	readme, err := os.ReadFile("README.md")
	if err != nil {
		return nil, err
	}

	for name, body := range map[string][]byte{"README.md": readme, "doc.txt": doc} {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
			return nil, err
		}
	}

	replies, errs := make([]string, readers), make([]error, readers)
	var wg sync.WaitGroup
	for i := range readers {
		wg.Go(func() { replies[i], errs[i] = read(dir) })
	}

	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}

	return replies, nil
}

func group(replies []string) []*flagged {
	var all []*flagged
	for reader, reply := range replies {
		for _, m := range wrongLine.FindAllStringSubmatch(reply, -1) {
			var f *flagged
			for _, g := range all {
				if sameSentence(g.quote, m[1]) {
					f = g
					break
				}
			}

			if f == nil {
				f = &flagged{quote: m[1], questions: map[int]string{}}
				all = append(all, f)
			}

			f.questions[reader] = m[2]
		}
	}

	return all
}

func read(dir string) (string, error) {
	cmd := exec.Command("claude", "-p", "--agent", "reader", "--no-session-persistence", "--output-format", "json",
		"--add-dir", dir)
	cmd.Stdin = strings.NewReader(filepath.Join(dir, "README.md") + "\n" + filepath.Join(dir, "doc.txt"))
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("claude: %w: %s", err, out)
	}

	var reply struct {
		Result  string `json:"result"`
		IsError bool   `json:"is_error"`
	}
	if err := json.Unmarshal(out, &reply); err != nil {
		return "", fmt.Errorf("claude's reply: %w", err)
	}

	if reply.IsError || reply.Result == "" {
		return "", fmt.Errorf("a reader gave no list: %s", out)
	}

	return reply.Result, nil
}

// Readers quote more or less of a sentence, so two quotes match when they share most words of the shorter one.
func sameSentence(a, b string) bool {
	short, long := strings.Fields(a), strings.Fields(b)
	if len(short) > len(long) {
		short, long = long, short
	}

	in := map[string]bool{}
	for _, w := range long {
		in[w] = true
	}

	shared := 0
	for _, w := range short {
		if in[w] {
			shared++
		}
	}

	return shared >= 3 && 10*shared >= 7*len(short)
}
