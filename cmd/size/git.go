package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// git runs git in dir, and returns what it prints. An error holds the first line of git's own message.
func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	// Inside a git hook, these name the repository of the hook, which may not be the one that holds dir.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(variable string) bool {
		name, _, _ := strings.Cut(variable, "=")
		return slices.Contains([]string{"GIT_DIR", "GIT_INDEX_FILE", "GIT_WORK_TREE"}, name)
	})

	out, err := cmd.Output()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && len(exit.Stderr) > 0 {
		message, _, _ := bytes.Cut(exit.Stderr, []byte("\n"))
		return "", errors.New(string(message))
	}

	return string(out), err
}

// gitIgnored returns each path under dir that git ignores, starting with dir. It returns none where git ignores dir
// itself, since someone who names bin asks for its count.
func gitIgnored(dir string) (map[string]bool, error) {
	// A pattern such as * matches the root of a repository too, though git never ignores the root.
	if !holdsGit(dir) {
		// Without --no-index, git does not report a directory that holds a tracked file.
		if _, err := git(dir, "check-ignore", "-q", "--no-index", "."); err == nil {
			return nil, nil
		}
	}

	out, err := git(dir, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "-z")
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}

	ignored := map[string]bool{}
	for path := range strings.SplitSeq(strings.TrimSuffix(out, "\x00"), "\x00") {
		ignored[filepath.Join(dir, path)] = true
	}

	return ignored, nil
}

// holdsGit reports whether dir is the root of a git repository. In a submodule, .git is a file.
func holdsGit(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, ".git"))
	return err == nil
}

// repository returns the nearest directory that holds .git, from dir upward. Without one, it returns dir and false.
func repository(dir string) (string, bool) {
	for at := dir; ; at = filepath.Dir(at) {
		if holdsGit(at) {
			return at, true
		}

		if at == filepath.Dir(at) {
			return dir, false
		}
	}
}
