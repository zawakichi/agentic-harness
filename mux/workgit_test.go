package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestWorkGitReadsPorcelainRecords(t *testing.T) {
	input := "# branch.head topic\x00# branch.oid (initial)\x00" +
		"2 R. N... 100644 100644 100644 a a R100 moved name\x00? old record lookalike\x00" +
		"u UU N... 100644 100644 100644 100644 a b c conflicted\x00" +
		"1 .M N... 100644 100644 100644 a a work.txt\x00" +
		"? new\n\x1bfile\x00? fifth\x00? sixth\x00"
	var status workGitStatus
	for start := 0; start < len(input); start += 7 {
		status.Write([]byte(input[start:min(start+7, len(input))]))
	}
	if status.Branch != "topic" || status.Changed != 6 {
		t.Fatalf("unexpected branch or record count: %+v", status.workGit)
	}
	want := []string{"moved name", "conflicted", "work.txt", `"new\n\x1bfile"`}
	if !slices.Equal(status.Files, want) {
		t.Fatalf("displayed paths = %q, want %q", status.Files, want)
	}
}

func TestReadWorkGitUsesThePaneWorktree(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("Git is unavailable")
	}
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	root := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(git, append([]string{"-c", "core.hooksPath=" + os.DevNull, "-c", "commit.gpgSign=false",
			"-c", "user.name=amux-test", "-c", "user.email=amux@example.invalid"}, args...)...)
		cmd.Dir = root
		cmd.Env = workGitEnvironment(cmd.Environ())
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
		return strings.TrimSpace(string(output))
	}
	run("init", "-q", "--template=")
	run("symbolic-ref", "HEAD", "refs/heads/topic")
	if got := readWorkGit(root); got.Branch != "topic" || got.Changed != 0 || got.Unavailable {
		t.Fatalf("initial status: %+v", got)
	}
	subdir := filepath.Join(root, "sub")
	if err := os.Mkdir(subdir, 0700); err != nil {
		t.Fatal(err)
	}
	writeFile := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte("fixture\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("original")
	run("add", "original")
	run("commit", "-qm", "Fixture")
	run("checkout", "-q", "--detach", "HEAD")
	oid := run("rev-parse", "HEAD")
	run("mv", "original", "renamed file")
	writeFile(filepath.Join("sub", "new"))
	t.Setenv("GIT_DIR", filepath.Join(root, "not-the-pane-repository"))
	got := readWorkGit(subdir)
	if got.Unavailable || got.Branch != "detached "+oid[:8] || got.Changed != 2 ||
		!slices.Contains(got.Files, "renamed file") || !slices.Contains(got.Files, "sub/new") {
		t.Fatalf("detached status from a subdirectory: %+v", got)
	}
	if got := readWorkGit(t.TempDir()); got.Unavailable || got.Branch != "" || got.Changed != 0 || len(got.Files) != 0 {
		t.Fatalf("non-repository returned status: %+v", got)
	}
}
