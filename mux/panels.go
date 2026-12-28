package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type panelPane struct {
	id, index, command, path string
	pid                      int
	active, dead, chief      bool
}

type panelView struct {
	work            []panelPane
	brief           string
	width, height   int
	visible, marked bool
}

func (e engine) panelView(paneID string) (panelView, error) {
	const format = "#{pane_id}\t#{@amux_panel}\t#{pane_index}\t#{pane_pid}\t#{pane_active}\t#{pane_dead}\t#{@harness_mux_role}\t#{pane_width}\t#{pane_height}\t#{window_active_sessions}\t#{@amux_brief}\t#{pane_current_command}\t#{pane_current_path}"
	output, err := e.command("list-panes", "-t", paneID, "-F", format)
	if err != nil {
		return panelView{}, err
	}
	var view panelView
	for _, line := range strings.Split(output, "\n") {
		fields := strings.SplitN(line, "\t", 13)
		if len(fields) != 13 || !paneIDPattern.MatchString(fields[0]) {
			continue
		}
		if fields[0] == paneID {
			view.width, _ = strconv.Atoi(fields[7])
			view.height, _ = strconv.Atoi(fields[8])
			view.visible = fields[9] != "0"
			view.marked = fields[1] != ""
			view.brief = fields[10]
		} else if fields[1] == "" {
			pid, _ := strconv.Atoi(fields[3])
			view.work = append(view.work, panelPane{
				id: fields[0], index: fields[2], pid: pid, active: fields[4] == "1", dead: fields[5] == "1",
				chief: sessionIDPattern.MatchString(fields[6]), command: fields[11], path: fields[12],
			})
		}
	}
	return view, nil
}

func runPanel(socket, side string) error {
	paneID := os.Getenv("TMUX_PANE")
	if !paneIDPattern.MatchString(paneID) || side != agentsPanel && side != contextPanel {
		return fmt.Errorf("invalid sidebar target")
	}
	e, err := workspaceEngine(socket)
	if err != nil {
		return err
	}
	var previous, workID, gitPath string
	var git workGit
	var lastGitRead time.Time
	for {
		view, err := e.panelView(paneID)
		if err != nil || view.width == 0 {
			return nil // The pane, window, or server has gone away.
		}
		if view.marked && len(view.work) == 0 {
			return nil // Allow the window to close after its final work pane exits.
		}
		if view.visible && view.marked {
			frame := panelFrame{width: view.width, height: view.height}
			if side == agentsPanel {
				processes, err := scanProcesses()
				renderAgents(&frame, windowAgents(view.work, processes), err != nil)
			} else {
				pane := currentWork(view.work, workID)
				workID = pane.id
				if pane.path != gitPath || time.Since(lastGitRead) >= 4*time.Second {
					gitPath, git = pane.path, readWorkGit(pane.path)
					lastGitRead = time.Now()
				}
				brief, err := parseBrief(view.brief)
				renderContext(&frame, pane, brief, git, err != nil)
			}
			if screen := frame.screen(); screen != previous {
				if _, err := fmt.Fprint(os.Stdout, screen); err != nil {
					return err
				}
				previous = screen
			}
			time.Sleep(time.Second)
		} else if view.marked {
			time.Sleep(2 * time.Second)
		} else {
			time.Sleep(100 * time.Millisecond)
		}
	}
}

func currentWork(panes []panelPane, previous string) panelPane {
	var current panelPane
	for _, pane := range panes {
		if pane.active {
			return pane
		}
		if current.id == "" || pane.id == previous {
			current = pane
		}
	}
	return current
}

const (
	nightRGB = "18;27;34"
	lightRGB = "255;195;136"
	panelBG  = "\x1b[48;2;" + nightRGB + "m"
	textFG   = "\x1b[38;2;221;234;236m"
	dimFG    = "\x1b[38;2;163;185;193m"
	mintFG   = "\x1b[38;2;150;227;195m"
	warmFG   = "\x1b[38;2;" + lightRGB + "m"
	blockBG  = "\x1b[48;2;36;52;62m"
)

type panelLine struct{ text, style string }

type panelFrame struct {
	width, height int
	lines         []panelLine
	art           bool
}

func (f *panelFrame) line(style, text string) {
	f.lines = append(f.lines, panelLine{text: text, style: style})
}

func (f *panelFrame) header(label string) {
	f.line(blockBG+textFG+"\x1b[1m", label)
	f.line(dimFG, "")
}

func (f *panelFrame) screen() string {
	var screen strings.Builder
	screen.WriteString("\x1b[?25l\x1b[0m" + panelBG + "\x1b[2J\x1b[H")
	for i, line := range f.lines {
		if i >= f.height {
			break
		}
		fmt.Fprintf(&screen, "\x1b[%d;1H\x1b[0m%s%s%s\x1b[K", i+1, panelBG, line.style, fitLine(" "+line.text, f.width-1))
	}
	if f.art {
		f.drawObservationHut(&screen)
	}
	screen.WriteString("\x1b[0m")
	return screen.String()
}

func fitLine(value string, limit int) string {
	line, _ := takeCells(value, limit)
	return line
}

func takeCells(value string, limit int) (string, string) {
	var line strings.Builder
	for offset, char := range value {
		if !unicode.IsPrint(char) {
			continue
		}
		width := 1
		if char > unicode.MaxASCII {
			// Keep a cell free for wide glyphs even when the terminal treats them as narrow.
			width = 2
		}
		if limit < width {
			return line.String(), value[offset:]
		}
		line.WriteRune(char)
		limit -= width
	}
	return line.String(), ""
}

func renderAgents(f *panelFrame, agents []agentEntry, incomplete bool) {
	f.header("エージェント")
	if incomplete {
		f.line(warmFG, "一部検出不可")
	} else if len(agents) == 0 {
		f.line(dimFG, "起動中なし")
	}
	for i, agent := range agents {
		if len(f.lines) >= f.height-1 && i < len(agents)-1 {
			f.line(dimFG, fmt.Sprintf("ほか %d 件", len(agents)-i))
			break
		}
		style, mark := mintFG, "▪"
		name := agent.name
		if agent.exited {
			style, mark = dimFG, "▫"
			name += " 終了"
		} else if agent.chief && name != "Chief" {
			name += " / Chief"
		}
		f.line(style, mark+" P"+agent.index+" "+name)
	}
}

func renderContext(f *panelFrame, pane panelPane, brief workBrief, git workGit, unreadable bool) {
	f.header("作業票")
	if pane.id != "" {
		name := pane.command
		if pane.dead {
			name = "終了"
		}
		context := "P" + pane.index + "  " + name
		if pane.path != "" && f.width >= 22 {
			context += " / " + filepath.Base(pane.path)
		}
		f.line(dimFG, context)
	}
	if unreadable {
		f.line(warmFG, "作業票を読み取れません")
	} else if brief.Task == "" && brief.Done == "" && brief.Next == "" && brief.Blocked == "" {
		f.line(dimFG, "未割り当て")
	} else {
		f.field("依頼", brief.Task, textFG)
		f.field("完了条件", brief.Done, textFG)
		f.field("次の一手", brief.Next, mintFG)
		f.field("確認待ち", brief.Blocked, warmFG)
	}
	if !brief.Check.FinishedAt.IsZero() {
		f.line(dimFG, "")
		f.line(blockBG+textFG, "検証")
		status, style := "成功", mintFG
		if brief.Check.ExitCode != 0 {
			status, style = fmt.Sprintf("失敗 (%d)", brief.Check.ExitCode), warmFG
		}
		f.line(style, status+"  "+brief.Check.FinishedAt.Local().Format("01/02 15:04"))
		f.line(textFG, brief.Check.Label)
	}
	if git.Branch != "" || git.Unavailable {
		f.line(dimFG, "")
		f.line(blockBG+textFG, "作業ツリー")
		if git.Unavailable {
			f.line(warmFG, "Git 状態を取得できません")
		} else {
			f.line(textFG, git.Branch)
			if git.Changed == 0 {
				f.line(dimFG, "変更なし")
			} else {
				f.line(dimFG, fmt.Sprintf("変更 %d 件", git.Changed))
				for _, file := range git.Files {
					f.line(dimFG, file)
				}
			}
		}
	}
	f.art = true
}

func (f *panelFrame) field(label, value, style string) {
	if value == "" {
		return
	}
	f.line(dimFG, "")
	f.line(blockBG+textFG, label)
	width := max(1, f.width-2)
	rows := 2
	if f.height < 30 {
		rows = 1
	}
	for i := 0; i < rows && value != ""; i++ {
		line, remainder := takeCells(value, width)
		if i == rows-1 && remainder != "" && width >= 4 {
			line = fitLine(line, width-2) + "…"
		}
		f.line(style, line)
		value = strings.TrimLeftFunc(remainder, unicode.IsSpace)
	}
}

func (f *panelFrame) drawObservationHut(screen *strings.Builder) {
	// A lit riverside hut and its reflection, two pixels per terminal row.
	pixels := [...]string{
		"000000000000000000",
		"000040000000000000",
		"000000003000000200",
		"000000033300030000",
		"000000333330020000",
		"000003333333020000",
		"000000225220020000",
		"001111225221111100",
		"111111222221111111",
		"000200006000020000",
		"000000066000000000",
		"002200002000000220",
	}
	colors := [...]string{nightRGB, "24;39;49", "37;56;68", "69;95;107", "115;155;158", lightRGB, "87;112;104"}
	width, height := len(pixels[0]), len(pixels)/2
	if f.width < width+2 || f.height < len(f.lines)+height+2 {
		return
	}
	for row := 0; row < height; row++ {
		fmt.Fprintf(screen, "\x1b[%d;%dH", f.height-height+row, (f.width-width)/2+1)
		for col := 0; col < width; col++ {
			top := colors[pixels[row*2][col]-'0']
			bottom := colors[pixels[row*2+1][col]-'0']
			fmt.Fprintf(screen, "\x1b[38;2;%sm\x1b[48;2;%sm▀", top, bottom)
		}
	}
}
