package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const skillFile = "skills/autonomous-run/SKILL.md"
const roleFile = "mux/chief.md"

type chiefLaunch struct {
	Command []string
	Dir     string
	Harness string
	Session string
}

func (e engine) startChief(sessionID, name string, cfg config, restart bool, initialPaneID string) error {
	panes, err := e.command("list-panes", "-s", "-t", sessionID, "-F", "#{pane_id}:#{@harness_mux_role}:#{pane_dead}:#{pane_pid}")
	if err != nil {
		return err
	}
	var paneID string
	for _, line := range strings.Split(panes, "\n") {
		fields := strings.Split(line, ":")
		if len(fields) != 4 || fields[1] != sessionID || !paneIDPattern.MatchString(fields[0]) {
			continue
		}
		pid, _ := strconv.Atoi(fields[3])
		if fields[2] == "0" && pid > 0 {
			_, err := e.command("set-option", "-p", "-t", fields[0], "remain-on-exit", "failed")
			return err
		}
		if fields[2] == "1" && !restart {
			return nil
		}
		paneID = fields[0]
		break
	}

	executable, err := executablePath()
	if err != nil {
		return err
	}
	harness, err := findHarness(cfg.HarnessDir, executable)
	if err != nil {
		return err
	}
	program, err := absoluteCommand(cfg.Chief.Command[0])
	if err != nil {
		return err
	}
	cwd, err := e.command("display-message", "-p", "-t", sessionID+":", "-F", "#{session_path}")
	if err != nil {
		return err
	}
	launch, err := json.Marshal(chiefLaunch{
		Command: append([]string{program}, cfg.Chief.Command[1:]...),
		Dir:     cwd,
		Harness: harness,
		Session: name,
	})
	if err != nil {
		return err
	}

	reuseInitial := paneID == "" && initialPaneID != ""
	if reuseInitial {
		paneID = initialPaneID
	}
	created := paneID == ""
	if created {
		paneID, err = e.command("new-window", "-dEP", "-F", "#{pane_id}", "-n", "chief", "-t", sessionID+":")
		if err != nil {
			return err
		}
		if !paneIDPattern.MatchString(paneID) {
			return fmt.Errorf("tmux did not report a Chief pane ID: %q", paneID)
		}
	}
	// Register the pane before spawning a command that can close it on success.
	args := []string{
		"set-option", "-p", "-t", paneID, "remain-on-exit", "failed", ";",
		"set-option", "-p", "-t", paneID, "@harness_mux_role", sessionID, ";",
		"set-option", "-t", sessionID, "@harness_mux_chief_pane", paneID,
	}
	if reuseInitial {
		args = append(args, ";", "rename-window", "-t", paneID, "chief")
	}
	args = append(args, ";", "respawn-pane", "-k", "-t", paneID, "--", tmuxArgument(executable), "__chief", base64.RawURLEncoding.EncodeToString(launch))
	_, err = e.command(args...)
	if err != nil && created {
		_, _ = e.command("kill-pane", "-t", paneID)
	}
	return err
}

func executablePath() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(executable); err == nil {
		return resolved, nil
	}
	return executable, nil
}

func findHarness(configured, executable string) (string, error) {
	if configured != "" {
		if !filepath.IsAbs(configured) {
			return "", errors.New("harness_dir must be absolute")
		}
		if isHarness(configured) {
			return configured, nil
		}
		return "", fmt.Errorf("harness_dir %q must contain %s and %s", configured, skillFile, roleFile)
	}
	for dir := filepath.Dir(executable); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if isHarness(dir) {
			return dir, nil
		}
	}
	return "", errors.New("set harness_dir to your Agentic Harness checkout")
}

func isHarness(dir string) bool {
	for _, path := range []string{skillFile, roleFile} {
		info, err := os.Stat(filepath.Join(dir, path))
		if err != nil || !info.Mode().IsRegular() {
			return false
		}
	}
	return true
}

func runChief(payload string) error {
	data, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return err
	}
	var launch chiefLaunch
	if err := json.Unmarshal(data, &launch); err != nil {
		return err
	}
	if len(launch.Command) == 0 || !filepath.IsAbs(launch.Command[0]) {
		return errors.New("invalid Chief command")
	}
	if err := os.Chdir(launch.Dir); err != nil {
		return err
	}
	for name, value := range map[string]string{
		"HARNESS_MUX_HARNESS_DIR":   launch.Harness,
		"HARNESS_MUX_HARNESS_SKILL": filepath.Join(launch.Harness, skillFile),
		"HARNESS_MUX_CHIEF_PROMPT":  filepath.Join(launch.Harness, roleFile),
		"HARNESS_MUX_SESSION":       launch.Session,
	} {
		if err := os.Setenv(name, value); err != nil {
			return err
		}
	}
	return syscall.Exec(launch.Command[0], launch.Command, os.Environ())
}
