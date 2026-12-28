package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const usage = `Usage: amux [-L socket-name] [-config file] [-f tmux.conf] [command]

  up [-d] [session]  Create or reattach to a session. Start its configured Chief.
  attach [session]  Attach to an existing session.
  list              List sessions.
  chief [session]   Start the Chief or restart it after it exits.
  brief [options]   View or update the work card. See amux brief --help.
  tmux <command>    Run a native command on the same tmux server.

The default command is up, the default session is work, and -d skips attachment.
`

var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,47}$`)

func main() {
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "amux:", err)
		var status interface{ ExitCode() int }
		if errors.As(err, &status) && status.ExitCode() > 0 {
			os.Exit(status.ExitCode())
		}
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 2 && args[0] == "__chief" {
		return runChief(args[1])
	}
	if len(args) == 3 && args[0] == "__panel" {
		return runPanel(args[1], args[2])
	}
	if len(args) == 3 && args[0] == "__workspace" {
		return runWorkspaceHook(args[1], args[2])
	}
	flags := flag.NewFlagSet("amux", flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprint(flags.Output(), usage) }
	socketName := flags.String("L", "default", "managed socket name")
	configPath := flags.String("config", "", "amux JSON configuration")
	tmuxConf := flags.String("f", "", "tmux configuration file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	command := "up"
	args = flags.Args()
	if len(args) > 0 {
		command, args = args[0], args[1:]
	}
	if command == "help" {
		fmt.Print(usage)
		return nil
	}
	if !namePattern.MatchString(*socketName) {
		return fmt.Errorf("invalid socket name %q", *socketName)
	}

	switch command {
	case "brief":
		name := currentSocketName()
		flags.Visit(func(option *flag.Flag) {
			if option.Name == "L" {
				name = *socketName
			}
		})
		engine, err := findEngine(name)
		if err != nil {
			return err
		}
		return runBrief(engine, args)
	case "list", "tmux":
		if command == "list" && len(args) != 0 {
			return errors.New("usage: amux list")
		}
		if command == "tmux" && len(args) == 0 {
			return errors.New("usage: amux tmux <command>")
		}
		engine, err := findEngine(*socketName)
		if err != nil {
			return err
		}
		if command == "list" {
			return engine.exec("list-sessions")
		}
		return engine.exec(args...)
	case "up", "attach", "chief":
	default:
		return fmt.Errorf("unknown command %q (see amux help)", command)
	}

	detached := false
	if command == "up" {
		upFlags := flag.NewFlagSet("up", flag.ContinueOnError)
		upFlags.BoolVar(&detached, "d", false, "leave the session detached")
		if err := upFlags.Parse(args); err != nil {
			return err
		}
		args = upFlags.Args()
	}
	name := "work"
	if len(args) > 0 {
		name = args[0]
	}
	if len(args) > 1 || !namePattern.MatchString(name) {
		return fmt.Errorf("expected one session name with letters, digits, underscores or hyphens")
	}
	engine, err := findEngine(*socketName)
	if err != nil {
		return err
	}
	if command == "attach" {
		id, err := engine.sessionID(name)
		if err != nil {
			return err
		}
		if err := engine.refreshWorkspace(id); err != nil {
			fmt.Fprintf(os.Stderr, "amux: workspace: %v\n", err)
		}
		return engine.attach(id)
	}

	cfg, err := loadConfig(*configPath)
	if err != nil {
		return err
	}
	if command == "chief" && len(cfg.Chief.Command) == 0 {
		return errors.New("set chief.command in the amux configuration first")
	}
	return start(engine, command, name, *tmuxConf, cfg, detached)
}

func start(engine engine, command, name, tmuxConf string, cfg config, detached bool) error {
	lock, err := engine.lock()
	if err != nil {
		return err
	}
	// Release before attaching. The tmux client can stay attached indefinitely.
	defer lock.Close()
	id, err := engine.sessionID(name)
	var initialPaneID string
	if err != nil && command == "up" {
		id, initialPaneID, err = engine.newSession(name, tmuxConf, cfg.Theme)
	}
	if err != nil {
		return err
	}

	var startupErr error
	if len(cfg.Chief.Command) > 0 {
		if err := engine.startChief(id, name, cfg, command == "chief", initialPaneID); err != nil {
			startupErr = fmt.Errorf("Chief startup failed: %w", err)
		}
	}
	if cfg.Theme == workspaceTheme {
		if err := engine.enableWorkspace(id); err != nil {
			startupErr = errors.Join(startupErr, fmt.Errorf("workspace setup failed: %w", err))
		}
	}
	if startupErr != nil {
		if command == "chief" || detached {
			return fmt.Errorf("session %q is available: %w", name, startupErr)
		}
		fmt.Fprintf(os.Stderr, "amux: %v\n", startupErr)
	}
	if command == "chief" || detached {
		return nil
	}
	if err := lock.Close(); err != nil {
		return err
	}
	return engine.attach(id)
}

func absoluteCommand(command string) (string, error) {
	if strings.ContainsRune(command, filepath.Separator) && !filepath.IsAbs(command) {
		return "", fmt.Errorf("use an absolute path for the executable %q", command)
	}
	path, err := exec.LookPath(command)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("executable %q must resolve to an absolute path", command)
	}
	return path, nil
}
