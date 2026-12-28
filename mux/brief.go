package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	briefOption     = "@amux_brief"
	briefFieldLimit = 240
	checkLabelLimit = 80
)

type workBrief struct {
	Task    string    `json:"task,omitempty"`
	Done    string    `json:"done,omitempty"`
	Next    string    `json:"next,omitempty"`
	Blocked string    `json:"blocked,omitempty"`
	Check   workCheck `json:"check"`
}

type workCheck struct {
	Label      string    `json:"label"`
	ExitCode   int       `json:"exit_code"`
	FinishedAt time.Time `json:"finished_at"`
}

type briefField struct {
	value string
	set   bool
}

func (field *briefField) String() string { return field.value }

func (field *briefField) Set(input string) error {
	value, err := checkedBriefText(input, briefFieldLimit)
	if err != nil {
		return err
	}
	field.value, field.set = value, true
	return nil
}

var briefEscape = regexp.MustCompile(`(?:\x1b\[|\x{009b})[0-?]*[ -/]*[@-~]|(?:\x1b\]|\x{009d})[^\x07\x1b\x{009c}]*(?:\x07|\x1b\\|\x{009c})`)

func cleanBriefText(value string) string {
	value = briefEscape.ReplaceAllString(value, "")
	return strings.TrimSpace(strings.Map(func(char rune) rune {
		switch {
		case unicode.IsSpace(char):
			return ' '
		case unicode.IsPrint(char):
			return char
		default:
			return -1
		}
	}, value))
}

func checkedBriefText(value string, limit int) (string, error) {
	value = cleanBriefText(value)
	if utf8.RuneCountInString(value) > limit {
		return "", fmt.Errorf("%d文字以内で入力してください", limit)
	}
	return value, nil
}

func parseBrief(raw string) (workBrief, error) {
	if raw == "" {
		return workBrief{}, nil
	}
	invalid := errors.New("作業票の保存形式が不正です")
	if len(raw) > 16*1024 {
		return workBrief{}, invalid
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return workBrief{}, invalid
	}
	var brief *workBrief
	if err := json.Unmarshal(data, &brief); err != nil || brief == nil {
		return workBrief{}, invalid
	}
	for _, field := range []*string{&brief.Task, &brief.Done, &brief.Next, &brief.Blocked} {
		*field, err = checkedBriefText(*field, briefFieldLimit)
		if err != nil {
			return workBrief{}, invalid
		}
	}
	brief.Check.Label, err = checkedBriefText(brief.Check.Label, checkLabelLimit)
	if err != nil {
		return workBrief{}, invalid
	}
	return *brief, nil
}

func runBrief(e engine, args []string) error {
	flags := flag.NewFlagSet("amux brief", flag.ContinueOnError)
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "amux brief [-t ウィンドウ] [--task 依頼 --done 完了条件 --next 次の一手 --blocked 確認待ち]")
		fmt.Fprintln(flags.Output(), "amux brief [-t ウィンドウ] check [-label ラベル] -- コマンド [引数...]")
	}
	var target string
	flags.Func("t", "対象ウィンドウ", func(value string) error {
		if value == "" {
			return errors.New("ウィンドウを指定してください")
		}
		target = value
		return nil
	})
	var task, done, next, blocked briefField
	flags.Var(&task, "task", "依頼")
	flags.Var(&done, "done", "完了条件")
	flags.Var(&next, "next", "次の一手")
	flags.Var(&blocked, "blocked", "確認待ち")
	if err := flags.Parse(args); err != nil {
		return err
	}
	patch := task.set || done.set || next.set || blocked.set
	if flags.NArg() > 0 {
		if flags.Arg(0) != "check" {
			return fmt.Errorf("不明な引数 %q", flags.Arg(0))
		}
		if patch {
			return errors.New("作業票の更新と検証コマンドは別々に指定してください")
		}
		return runBriefCheck(e, target, flags.Args()[1:])
	}
	window, err := briefWindow(e, target)
	if err != nil {
		return err
	}
	if !patch {
		brief, err := e.readBrief(window)
		if err != nil {
			return err
		}
		return printBrief(brief)
	}
	return e.updateBrief(window, func(brief *workBrief) bool {
		if task.set && brief.Task != task.value {
			brief.Task = task.value
			brief.Check = workCheck{}
		}
		if done.set {
			brief.Done = done.value
		}
		if next.set {
			brief.Next = next.value
		}
		if blocked.set {
			brief.Blocked = blocked.value
		}
		return true
	})
}

func briefWindow(e engine, target string) (string, error) {
	if target == "" {
		target = os.Getenv("TMUX_PANE")
		if !e.inside || !paneIDPattern.MatchString(target) {
			return "", errors.New("amux の外からは -t で対象ウィンドウを指定してください")
		}
	}
	// Unlike display-message, list-panes fails if tmux cannot resolve the target.
	output, err := e.command("-N", "list-panes", "-t", tmuxArgument(target), "-F", "#{window_id}")
	if err != nil {
		return "", err
	}
	window, _, _ := strings.Cut(output, "\n")
	if !windowIDPattern.MatchString(window) {
		return "", fmt.Errorf("ウィンドウ %q を特定できません", target)
	}
	return window, nil
}

func (e engine) readBrief(window string) (workBrief, error) {
	raw, err := e.command("-N", "show-options", "-wqv", "-t", window, briefOption)
	if err != nil {
		return workBrief{}, err
	}
	return parseBrief(raw)
}

func (e engine) updateBrief(window string, update func(*workBrief) bool) error {
	lock, err := e.lock()
	if err != nil {
		return err
	}
	defer lock.Close()
	brief, err := e.readBrief(window)
	if err != nil {
		return err
	}
	if !update(&brief) {
		return nil
	}
	data, err := json.Marshal(brief)
	if err != nil {
		return err
	}
	_, err = e.command("-N", "set-option", "-w", "-t", window, briefOption, base64.RawURLEncoding.EncodeToString(data))
	return err
}

func printBrief(brief workBrief) error {
	value := func(text string) string {
		if text == "" {
			return "未記入"
		}
		return text
	}
	check := "未実行"
	if !brief.Check.FinishedAt.IsZero() {
		check = fmt.Sprintf("%s（終了コード %d、%s）", brief.Check.Label, brief.Check.ExitCode,
			brief.Check.FinishedAt.Local().Format("2006-01-02 15:04:05 MST"))
	}
	_, err := fmt.Fprintf(os.Stdout, "依頼　　 %s\n完了条件 %s\n次の一手 %s\n確認待ち %s\n検証　　 %s\n",
		value(brief.Task), value(brief.Done), value(brief.Next), value(brief.Blocked), check)
	return err
}

type checkSignalError struct{ signal syscall.Signal }

func (err checkSignalError) Error() string {
	return "検証コマンドがシグナルで終了しました（" + err.signal.String() + "）"
}
func (err checkSignalError) ExitCode() int { return 128 + int(err.signal) }

func runBriefCheck(e engine, target string, args []string) error {
	flags := flag.NewFlagSet("amux brief check", flag.ContinueOnError)
	label := flags.String("label", "", "検証ラベル")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "amux brief [-t ウィンドウ] check [-label ラベル] -- コマンド [引数...]")
	}
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		return flags.Parse(args)
	}
	separator := slices.Index(args, "--")
	if separator < 0 || separator == len(args)-1 {
		return errors.New("check では -- の後に実行するコマンドを指定してください")
	}
	if err := flags.Parse(args[:separator]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("check のオプションは -- の前に指定してください")
	}
	command := args[separator+1:]
	cleanLabel, err := checkedBriefText(*label, checkLabelLimit)
	if err != nil {
		return err
	}
	if cleanLabel == "" {
		name := []rune(cleanBriefText(filepath.Base(command[0])))
		cleanLabel = string(name[:min(len(name), checkLabelLimit)])
	}
	window, err := briefWindow(e, target)
	if err != nil {
		return err
	}
	initial, err := e.readBrief(window)
	if err != nil {
		return err
	}
	// The child shares the terminal's foreground process group. Keep the parent
	// alive on Ctrl+C so it can save the child's actual result before exiting.
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	runErr := cmd.Run()
	check := workCheck{Label: cleanLabel, FinishedAt: time.Now().UTC()}
	if runErr != nil {
		var status *exec.ExitError
		if !errors.As(runErr, &status) {
			return fmt.Errorf("検証コマンドを開始できません（%w）", runErr)
		}
		check.ExitCode = status.ExitCode()
		if wait, ok := status.Sys().(syscall.WaitStatus); ok && wait.Signaled() {
			signalErr := checkSignalError{signal: wait.Signal()}
			check.ExitCode, runErr = signalErr.ExitCode(), signalErr
		}
	}
	taskChanged := false
	err = e.updateBrief(window, func(brief *workBrief) bool {
		if brief.Task != initial.Task {
			taskChanged = true
			return false
		}
		if brief.Check.FinishedAt.After(check.FinishedAt) {
			return false
		}
		brief.Check = check
		return true
	})
	if taskChanged {
		fmt.Fprintln(os.Stderr, "依頼が更新されたため、検証結果の記録を見送りました")
	}
	return errors.Join(runErr, err)
}
