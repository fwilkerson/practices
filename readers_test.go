package practices_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/fwilkerson/practices/claim"
)

func TestReaders(t *testing.T) {
	t.Parallel()
	bin := filepath.Join(t.TempDir(), "readers")
	out, err := exec.Command("go", "build", "-o", bin, ".kiln/monitors/rework/lib/readers.go").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	for name, tt := range map[string]struct {
		replies [3]string
		fails   bool
	}{
		"two readers grade one sentence wrong": {
			[3]string{`wrong: "Pass the text of the file to Check." => Which text?`,
				`- **wrong** "Pass the text of the file" => Bytes?`, `stop: "Walk skips it." => What?`}, true,
		},
		"each wrong is about another sentence": {
			[3]string{`wrong: "Pass the text of the file to Check." => Which text?`,
				`wrong: "Walk calls visit for each Go file." => Which path?`, "None."}, false,
		},
		"one reader quotes a sentence twice": {
			[3]string{"wrong: \"Pass the text of the file.\" => A?\nwrong: \"Pass the text of the file.\" => B?", "None.",
				"None."}, false,
		},
		"every reader only stops": {
			[3]string{`stop: "Pass the text of the file." => A?`, `stop: "Pass the text of the file." => B?`,
				`stop: "Pass the text of the file." => C?`}, false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// This stand-in for claude gives each run the next reply. With set -C, > fails for a reply that another run
			// took. Two runs of the mkdir of Ubuntu 26.04 can both create one directory.
			dir := t.TempDir()
			for i, reply := range tt.replies {
				body, err := json.Marshal(map[string]string{"result": reply})
				claim.Must(t, err)
				claim.Must(t, os.WriteFile(filepath.Join(dir, strconv.Itoa(i)), body, 0o600))
			}

			fake := "#!/bin/sh\ncd '" + dir + "'\nset -C\n" +
				"for i in 0 1 2; do (: >taken$i) 2>/dev/null && exec cat $i; done\n"
			claim.Must(t, os.WriteFile(filepath.Join(dir, "claude"), []byte(fake), 0o700))
			cmd := exec.Command(bin, "claim")
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"))
			out, err := cmd.CombinedOutput()
			if failed := err != nil; failed != tt.fails {
				t.Errorf("readers failed = %v; want %v\n%s", failed, tt.fails, out)
			}
		})
	}
}
