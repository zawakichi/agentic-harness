package main

import (
	"fmt"
	"strings"
)

type workerWindow struct {
	index, name, task string
	agents            []agentEntry
}

func (e engine) workerWindows(session, chiefWindow string, tree agentProcessTree) ([]workerWindow, error) {
	const format = agentPaneFormat + "\t#{window_id}\t#{window_index}\t#{@amux_brief}\t#{pane_current_command}\t#{window_name}"
	output, err := e.command("-N", "list-panes", "-s", "-t", session+":", "-F", format)
	if err != nil {
		return nil, err
	}

	var windows []workerWindow
	var lastWindow string
	chiefInSession := false
	for _, row := range strings.Split(output, "\n") {
		fields := strings.SplitN(row, "\t", 12)
		if len(fields) != 12 || !paneIDPattern.MatchString(fields[0]) || !windowIDPattern.MatchString(fields[7]) {
			continue
		}
		window := fields[7]
		if window == chiefWindow {
			chiefInSession = true
			continue
		}
		pane := parseAgentPane(fields, fields[10])
		if fields[1] != "" || pane.chief || pane.dead {
			continue
		}
		agents := tree.appendPaneAgents(nil, pane)
		if len(agents) == 0 {
			continue
		}
		// list-panes -s groups panes by window in session window order.
		if window != lastWindow {
			lastWindow = window
			brief, err := parseBrief(fields[9])
			task := "依頼未登録"
			if err != nil {
				task = "作業票読取不可"
			} else if brief.Task != "" {
				task = "依頼 " + brief.Task
			}
			windows = append(windows, workerWindow{index: fields[8], name: fields[11], task: task})
		}
		current := &windows[len(windows)-1]
		current.agents = append(current.agents, agents...)
	}
	if !chiefInSession {
		return nil, fmt.Errorf("Chief window %s is absent from session %s", chiefWindow, session)
	}
	return windows, nil
}

func renderWorkers(f *panelFrame, windows []workerWindow, height int, incomplete, unavailable bool) {
	if unavailable {
		f.heading("担当一覧")
		if height > 1 {
			f.line(warmFG, "一覧取得不可")
		}
		return
	}
	total := 0
	for _, window := range windows {
		total += len(window.agents)
	}
	title := fmt.Sprintf("担当 %d 件", total)
	if f.width < 12 {
		title = fmt.Sprintf("%d 担当", total)
	}
	if incomplete {
		title += "（暫定）"
	}
	f.heading(title)

	// Keep each visible window's name, task, and at least one agent together.
	limit := height
	if needed := len(f.lines) + 2*len(windows) + total; needed > height && height-len(f.lines) > 3 {
		limit-- // Leave an overflow row without displacing the first window.
	}
	shown := 0
	for _, window := range windows {
		rows := limit - len(f.lines)
		if rows < 3 {
			break
		}
		f.workerLine(mintFG, window.index+": "+window.name)
		f.workerLine(textFG, window.task)
		for _, agent := range window.agents[:min(len(window.agents), rows-2)] {
			f.workerLine(dimFG, "P"+agent.index+" "+agent.name)
			shown++
		}
	}
	if shown < total && len(f.lines) < height {
		f.line(dimFG, fmt.Sprintf("ほか %d 件", total-shown))
	}
}

func (f *panelFrame) workerLine(style, value string) {
	width := f.width - 2
	line, rest := takeCells(value, width)
	if rest != "" && width >= 4 {
		line = fitLine(line, width-2) + "…"
	}
	f.line(style, line)
}
