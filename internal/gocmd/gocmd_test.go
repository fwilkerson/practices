package gocmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fwilkerson/practices/claim"
)

func TestCommand(t *testing.T) {
	full, err := filepath.Abs("gocmd.go")
	claim.Must(t, err)
	const trimmed = "example.com/shop/gocmd.go"
	for name, tc := range map[string]struct{ source, goflags, stored, want string }{
		"a test built without -trimpath": {source: full, goflags: "-mod=mod", want: "-mod=mod\n"},
		"a test built with -trimpath":    {source: trimmed, goflags: "-mod=mod", want: "-mod=mod -trimpath\n"},
		"no other flag":                  {source: trimmed, want: "-trimpath\n"},
		"a flag that go env -w stored":   {source: trimmed, stored: "-mod=mod", want: "-mod=mod -trimpath\n"},
	} {
		t.Run(name, func(t *testing.T) {
			stored := filepath.Join(t.TempDir(), "env")
			claim.Must(t, os.WriteFile(stored, []byte("GOFLAGS="+tc.stored+"\n"), 0o644))
			t.Setenv("GOENV", stored)
			t.Setenv("GOFLAGS", tc.goflags)
			got, err := command(tc.source, t.TempDir(), "env", "GOFLAGS").Output()
			if !claim.Holds(err == nil, string(got) == tc.want) {
				t.Errorf("the go command runs with GOFLAGS %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}
