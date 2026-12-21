package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fwilkerson/practices"
	"github.com/fwilkerson/practices/capture"
	"github.com/fwilkerson/practices/claim"
)

// shop is a module with a doc, a package doc, a comment and a message, by each file's path.
var shop = map[string]string{
	"go.mod":    "module example.com/shop\n\ngo 1.27\n",
	"README.md": "# Shop\n\nShop sells food.\n\n- It takes cards.\n",
	"shop.go": "// Package shop sells food.\npackage shop\n\nimport \"errors\"\n\n" +
		"// ErrNoOrder is the error for an order that does not exist.\n" +
		"var ErrNoOrder = errors.New(\"no such order\")\n",
}

// labels is a labels sheet of two test items: a comment that fails, and a doc that passes.
const labels = "## 1. comment: order.go:3\n\nUse: test\nPiece: Total is what\nVerdict: fail\n\n" +
	"```go\n// Total is what the order costs.\nfunc Total() int { return 1 }\n```\n\n" +
	"## 2. doc: README.md:3\n\nUse: test\nPiece: Shop sells\nVerdict: pass\n\n```text\nShop sells food.\n```\n"

// TestCommand lists the pieces of shop, records a reply that fails one, and lists them again. Each run of the
// command has a home of its own, so its record starts empty.
func TestCommand(t *testing.T) {
	bin, dir, home := filepath.Join(t.TempDir(), "prose"), t.TempDir(), t.TempDir()
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	// The go command keeps its cache under the home too, so each run keeps the developer's.
	goEnv, err := exec.Command("go", "env", "GOCACHE", "GOPATH").Output()
	claim.Must(t, err)
	caches := strings.Fields(string(goEnv))
	claim.Must(t, os.WriteFile(filepath.Join(home, "go.mod"), []byte("not a go.mod\n"), 0o644))

	for name, body := range shop {
		claim.Must(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644))
	}

	run := func(in, state, stdin string, args ...string) string {
		cmd := exec.Command(bin, args...)
		cmd.Dir, cmd.Stdin = in, strings.NewReader(stdin)
		cmd.Env = append(os.Environ(), "HOME="+home, "XDG_CACHE_HOME="+filepath.Join(home, ".cache"),
			"GOCACHE="+caches[0], "GOPATH="+caches[1])
		out, _ := cmd.CombinedOutput()
		shown := strings.ReplaceAll(strings.ReplaceAll(string(out), bin, "prose"), home+string(filepath.Separator), "")
		capture.Text(t, state, "$ go tool prose "+strings.Join(args, " ")+"\n"+shown)
		return string(out)
	}

	listed := run(dir, "a module whose pieces none passed", "", ".")
	claim.Must(t, os.WriteFile(filepath.Join(dir, "pieces.txt"), []byte(listed), 0o644))
	reply := "README.md:5  fail: needed\nreason     the line says again what the one above says\n" +
		"evidence   README.md:3\n\nREADME.md  judged 2, passed 1\n"
	run(dir, "a reply that judges one file of two", reply, "-record", "pieces.txt")
	run(dir, "a reply that judged fewer pieces than the list holds", reply+"shop.go  judged 1, passed 1\n", "-record",
		"pieces.txt")
	run(dir, "a reply that passed fewer pieces than it left unfailed", reply+"shop.go  judged 2, passed 1\n", "-record",
		"pieces.txt")
	reply += "shop.go  judged 2, passed 2\n"
	run(dir, "a reply that fails one piece of four", reply, "-record", "pieces.txt")
	if left := run(dir, "the piece that failed", "", "."); strings.Count(left, "\n") != 1 {
		t.Errorf("after the reply, prose listed:\n%s\nwant the one piece that failed", left)
	}

	claim.Must(t, os.WriteFile(filepath.Join(dir, "reply.txt"), []byte(reply), 0o644))
	run(dir, "a list that is no list of pieces", "", "-record", "reply.txt")
	run(dir, "a message that no capture holds", "", "-unshown")
	run(home, "a go.mod that go cannot read", "", "-unshown")
	run(dir, "a list of the flags", "", "-h")

	claim.Must(t, os.WriteFile(filepath.Join(dir, "labels.md"), []byte(labels), 0o644))
	run(dir, "the test items of a labels sheet", "", "-labels", "labels.md")
	claim.Must(t, os.WriteFile(filepath.Join(dir, "verdicts.txt"), []byte("blind.md:19  fail: clear\n"), 0o644))
	run(dir, "a reply that fails the pass and misses the fail", "", "-score", "labels.md", "verdicts.txt")
	claim.Must(t, os.WriteFile(filepath.Join(dir, "labels.md"), []byte(strings.Replace(labels, "Piece: Total",
		"Piece: Sum", 1)), 0o644))
	run(dir, "a labels sheet whose Piece is in no line", "", "-labels", "labels.md")

	agent := filepath.Join(dir, ".claude", "agents", "prose.md")
	claim.Must(t, os.MkdirAll(filepath.Dir(agent), 0o755))
	claim.Must(t, os.WriteFile(agent, []byte("An agent of the project's own.\n"), 0o644))
	run(dir, "an agent file with no last line of the agent's", "", ".")
	claim.Must(t, os.WriteFile(agent, []byte("# Prose\n\n## Comment\n\n"+practices.ProseMark+"\n"), 0o644))
	run(dir, "an agent file with no section for a doc", "", ".")
}
