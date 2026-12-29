package main

import (
	_ "embed"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

//go:embed workspace.conf
var workspaceStyle string

var windowIDPattern = regexp.MustCompile(`^@[0-9]+$`)

const (
	agentsPanel          = "agents"
	contextPanel         = "context"
	workspaceRevision    = "3"
	agentsPanelRevision  = "4"
	contextPanelRevision = "4"
)

func panelRevision(panel string) string {
	if panel == contextPanel {
		return contextPanelRevision
	}
	return agentsPanelRevision
}

func workspaceConfig() string {
	return workspaceStyle + "\nset -g @amux_appearance " + workspaceRevision + "\n"
}

func (e engine) enableWorkspace(session string) error {
	appearance, err := e.command("show-options", "-gqv", "@amux_appearance")
	if err != nil {
		return err
	}
	if appearance != workspaceRevision {
		// An older server may still be hosting live Chief and shell processes.
		file, err := e.writeConfigFile(workspaceConfig())
		if err != nil {
			return err
		}
		defer os.Remove(file)
		if _, err := e.command("source-file", file); err != nil {
			return err
		}
	}
	executable, err := executablePath()
	if err != nil {
		return err
	}
	// tmux expands the hook formats, then run-shell passes the result to sh.
	command := shellQuote(strings.ReplaceAll(executable, "#", "##")) + " __workspace " +
		shellQuote(e.socket) + " '#{window_id}'"
	hook := "run-shell -b " + shellQuote(command)
	if _, err := e.command("set-hook", "-t", session, "after-new-window[327]", hook, ";",
		"set-option", "-t", session, "@amux_workspace", "on"); err != nil {
		return err
	}
	return e.layoutSession(session)
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func (e engine) refreshWorkspace(session string) error {
	enabled, err := e.command("show-options", "-qv", "-t", session, "@amux_workspace")
	if err != nil || enabled != "on" {
		return err
	}
	lock, err := e.lock()
	if err != nil {
		return err
	}
	defer lock.Close()
	return e.enableWorkspace(session)
}

func (e engine) layoutSession(session string) error {
	windows, err := e.command("list-windows", "-t", session, "-F", "#{window_id}")
	if err != nil {
		return err
	}
	executable, err := executablePath()
	if err != nil {
		return err
	}
	for _, window := range strings.Fields(windows) {
		if err := e.layoutWindow(window, executable); err != nil {
			return err
		}
	}
	return nil
}

func workspaceEngine(socket string) (engine, error) {
	binary, err := absoluteCommand("tmux")
	return engine{binary: binary, socket: socket}, err
}

func runWorkspaceHook(socket, window string) error {
	if !windowIDPattern.MatchString(window) {
		return fmt.Errorf("invalid workspace hook target %q", window)
	}
	e, err := workspaceEngine(socket)
	if err != nil {
		return err
	}
	lock, err := e.lock()
	if err != nil {
		return err
	}
	defer lock.Close()
	executable, err := executablePath()
	if err != nil {
		return err
	}
	return e.layoutWindow(window, executable)
}

func (e engine) layoutWindow(window, executable string) error {
	if !windowIDPattern.MatchString(window) {
		return fmt.Errorf("invalid workspace window %q", window)
	}
	const format = "#{pane_id}:#{@amux_panel}:#{window_width}:#{window_zoomed_flag}:#{@amux_panel_revision}:#{pane_dead}"
	output, err := e.command("list-panes", "-t", window, "-F", format)
	if err != nil {
		return err
	}
	var anchor string
	var windowWidth int
	panels := make(map[string]bool, 2)
	for _, row := range strings.Split(output, "\n") {
		fields := strings.Split(row, ":")
		if len(fields) != 6 || !paneIDPattern.MatchString(fields[0]) {
			continue
		}
		if fields[3] == "1" {
			return nil
		}
		if fields[1] == agentsPanel || fields[1] == contextPanel {
			panels[fields[1]] = true
			if fields[4] != panelRevision(fields[1]) || fields[5] == "1" {
				if err := e.reloadPanel(fields[0], executable, fields[1]); err != nil {
					return err
				}
			}
		} else {
			anchor = fields[0]
			windowWidth, _ = strconv.Atoi(fields[2])
		}
	}
	if anchor == "" || windowWidth < 12 {
		return nil
	}
	leftWidth := min(25, windowWidth/4)
	var left string
	if !panels[agentsPanel] {
		left, err = e.splitPanel(anchor, executable, agentsPanel, "-bdhPf", leftWidth)
		if err != nil {
			return err
		}
	}
	if !panels[contextPanel] {
		if _, err := e.splitPanel(anchor, executable, contextPanel, "-dhPf", min(31, windowWidth/4)); err != nil {
			return err
		}
		if left != "" {
			// The full-height right split shrinks both existing columns.
			_, err = e.command("resize-pane", "-t", left, "-x", strconv.Itoa(leftWidth))
		}
	}
	return err
}

func (e engine) splitPanel(anchor, executable, panel, flags string, width int) (string, error) {
	pane, err := e.command("split-window", flags, "-t", anchor, "-l", strconv.Itoa(width), "-F", "#{pane_id}",
		"--", tmuxArgument(executable), "__panel", e.socket, panel)
	if err != nil {
		return "", err
	}
	if !paneIDPattern.MatchString(pane) {
		return "", fmt.Errorf("tmux did not report a %s pane ID: %q", panel, pane)
	}
	_, err = e.command("set-option", "-p", "-t", pane, "remain-on-exit", "off", ";",
		"set-option", "-p", "-t", pane, "@amux_panel", panel, ";",
		"set-option", "-p", "-t", pane, "@amux_panel_revision", panelRevision(panel), ";", "select-pane", "-d", "-t", pane)
	if err != nil {
		_, _ = e.command("kill-pane", "-t", pane)
	}
	return pane, err
}

func (e engine) reloadPanel(pane, executable, panel string) error {
	_, err := e.command("respawn-pane", "-k", "-t", pane, "--", tmuxArgument(executable), "__panel", e.socket, panel, ";",
		"set-option", "-p", "-t", pane, "@amux_panel_revision", panelRevision(panel), ";", "select-pane", "-d", "-t", pane)
	return err
}
