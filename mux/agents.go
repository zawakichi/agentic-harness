package main

import (
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

var agentNames = map[string]string{
	"aider":    "Aider",
	"claude":   "Claude Code",
	"codex":    "Codex",
	"copilot":  "Copilot",
	"gemini":   "Gemini CLI",
	"opencode": "OpenCode",
}

type agentProcess struct {
	pid, parent int
	name        string
}

type agentEntry struct {
	name   string
	index  string
	chief  bool
	exited bool
}

func scanProcesses() ([]agentProcess, error) {
	output, err := exec.Command("ps", "-xo", "pid=,ppid=,ucomm=,args=").Output()
	if err != nil {
		return nil, err
	}
	return parseProcesses(string(output)), nil
}

func parseProcesses(output string) []agentProcess {
	var processes []agentProcess
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pid, _ := strconv.Atoi(fields[0])
		parent, _ := strconv.Atoi(fields[1])
		if pid > 0 {
			processes = append(processes, agentProcess{pid: pid, parent: parent, name: processAgent(fields[2], fields[3:])})
		}
	}
	return processes
}

func namedAgent(command string) string {
	return agentNames[strings.ToLower(filepath.Base(command))]
}

func processAgent(command string, args []string) string {
	if name := namedAgent(command); name != "" || len(args) == 0 {
		return name
	}
	// Recognize Node, Python and shell launchers by their first script or module.
	// Later arguments can contain prompts or filenames unrelated to the process.
	switch filepath.Base(command) {
	case "node", "bun", "python", "python3", "sh", "bash", "zsh":
	default:
		return ""
	}
	for _, arg := range args[1:] {
		switch arg {
		case "-c", "-e", "--eval":
			return ""
		case "-m", "--", "--no-warnings":
			continue
		}
		file := filepath.Base(arg)
		file = strings.TrimSuffix(file, filepath.Ext(file))
		if name := namedAgent(file); name != "" {
			return name
		}
		if filepath.Ext(arg) == ".js" {
			for _, dependency := range []struct{ path, name string }{
				{"/@anthropic-ai/claude-code/", "Claude Code"},
				{"/@google/gemini-cli/", "Gemini CLI"},
				{"/@github/copilot/", "Copilot"},
			} {
				if strings.Contains(arg, dependency.path) {
					return dependency.name
				}
			}
		}
		return ""
	}
	return ""
}

type agentProcessTree struct {
	byParent map[int][]agentProcess
	byPID    map[int]agentProcess
}

func indexAgentProcesses(processes []agentProcess) agentProcessTree {
	tree := agentProcessTree{
		byParent: make(map[int][]agentProcess),
		byPID:    make(map[int]agentProcess, len(processes)),
	}
	for _, process := range processes {
		tree.byPID[process.pid] = process
		tree.byParent[process.parent] = append(tree.byParent[process.parent], process)
	}
	return tree
}

func (tree agentProcessTree) windowAgents(panes []panelPane) []agentEntry {
	var entries []agentEntry
	for _, pane := range panes {
		entries = tree.appendPaneAgents(entries, pane)
	}
	return entries
}

func (tree agentProcessTree) appendPaneAgents(entries []agentEntry, pane panelPane) []agentEntry {
	if pane.dead {
		if pane.chief {
			entries = append(entries, agentEntry{name: "Chief", index: pane.index, chief: true, exited: true})
		}
		return entries
	}
	names := make(map[string]bool)
	if name := namedAgent(pane.command); name != "" {
		names[name] = true
	}
	if root, exists := tree.byPID[pane.pid]; exists {
		queue := []agentProcess{root}
		visited := make(map[int]bool)
		for len(queue) > 0 {
			process := queue[0]
			queue = queue[1:]
			if visited[process.pid] {
				continue
			}
			if process.name != "" {
				names[process.name] = true
			}
			queue = append(queue, tree.byParent[process.pid]...)
		}
	}
	if len(names) == 0 && pane.chief {
		names["Chief"] = true
	}
	ordered := make([]string, 0, len(names))
	for name := range names {
		ordered = append(ordered, name)
	}
	sort.Strings(ordered)
	for _, name := range ordered {
		entries = append(entries, agentEntry{name: name, index: pane.index, chief: pane.chief})
	}
	return entries
}
