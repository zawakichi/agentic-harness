package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type workGit struct {
	Branch      string
	Files       []string
	Changed     int
	Unavailable bool
}

func readWorkGit(path string) workGit {
	if !filepath.IsAbs(path) {
		return workGit{}
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return workGit{}
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return workGit{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, git, "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false",
		"-c", "status.submoduleSummary=false", "status", "--porcelain=v2", "--branch", "-z",
		"--no-ahead-behind", "--renames", "--untracked-files=all", "--ignore-submodules=dirty")
	cmd.Dir = path
	cmd.Env = workGitEnvironment(cmd.Environ())
	cmd.WaitDelay = 100 * time.Millisecond
	var status workGitStatus
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &status, &stderr
	if err := cmd.Run(); err != nil {
		message := stderr.String()
		if strings.Contains(message, "not a git repository") || strings.Contains(message, "must be run in a work tree") {
			return workGit{}
		}
		return workGit{Unavailable: true}
	}
	if status.Branch == "(detached)" {
		status.Branch = "detached " + status.oid[:min(8, len(status.oid))]
	}
	return status.workGit
}

func workGitEnvironment(env []string) []string {
	clean := make([]string, 0, len(env)+6)
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		switch name {
		case "GIT_DIR", "GIT_COMMON_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_PREFIX", "GIT_IMPLICIT_WORK_TREE":
			// The pane's directory selects the worktree.
			continue
		}
		clean = append(clean, entry)
	}
	return append(clean, "LC_ALL=C", "GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=", "GIT_TERMINAL_PROMPT=0")
}

// workGitStatus incrementally consumes Git's NUL-separated porcelain records.
// Keep only the displayed paths even when the worktree has many changes.
type workGitStatus struct {
	workGit
	oid        string
	pending    []byte
	skipSource bool
}

func (s *workGitStatus) Write(data []byte) (int, error) {
	size := len(data)
	for len(data) > 0 {
		part, rest, complete := bytes.Cut(data, []byte{0})
		s.pending = append(s.pending, part...)
		if complete {
			s.consume(string(s.pending))
			s.pending = s.pending[:0]
		}
		data = rest
	}
	return size, nil
}

func (s *workGitStatus) consume(record string) {
	if s.skipSource {
		// A rename record is followed by its old path without a record prefix.
		s.skipSource = false
		return
	}
	if head, ok := strings.CutPrefix(record, "# branch.head "); ok {
		s.Branch = gitDisplayPath(head)
		return
	}
	if oid, ok := strings.CutPrefix(record, "# branch.oid "); ok {
		s.oid = oid
		return
	}
	var fields int
	switch {
	case strings.HasPrefix(record, "1 "):
		fields = 9
	case strings.HasPrefix(record, "2 "):
		fields = 10
		s.skipSource = true
	case strings.HasPrefix(record, "u "):
		fields = 11
	case strings.HasPrefix(record, "? "):
		fields = 2
	default:
		return
	}
	parts := strings.SplitN(record, " ", fields)
	if len(parts) != fields {
		return
	}
	s.Changed++
	if len(s.Files) < 4 {
		s.Files = append(s.Files, gitDisplayPath(parts[fields-1]))
	}
}

func gitDisplayPath(value string) string {
	if !utf8.ValidString(value) || strings.ContainsFunc(value, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return strconv.QuoteToGraphic(value)
	}
	return value
}
