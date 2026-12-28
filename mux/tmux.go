package main

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

//go:embed defaults.conf
var tmuxDefaults string

var sessionIDPattern = regexp.MustCompile(`^\$[0-9]+$`)
var paneIDPattern = regexp.MustCompile(`^%[0-9]+$`)

type engine struct {
	binary string
	socket string
	inside bool
}

func engineDir() string {
	return fmt.Sprintf("/tmp/harness-mux-%d", os.Getuid())
}

func currentSocketName() string {
	socket, _, _ := strings.Cut(os.Getenv("TMUX"), ",")
	name, ok := strings.CutSuffix(filepath.Base(socket), ".sock")
	if ok && filepath.Dir(socket) == engineDir() && namePattern.MatchString(name) {
		return name
	}
	return "default"
}

func findEngine(name string) (engine, error) {
	binary, err := absoluteCommand("tmux")
	if err != nil {
		return engine{}, errors.New("tmux 3.8 or later is required on PATH")
	}
	// Use the original socket namespace to reconnect to existing sessions.
	dir := engineDir()
	if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return engine{}, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return engine{}, err
	}
	if !info.IsDir() || info.Mode().Perm() != 0700 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return engine{}, fmt.Errorf("%s must be a private directory owned by the current user (0700)", dir)
	}
	socket := filepath.Join(dir, name+".sock")
	inside := strings.HasPrefix(os.Getenv("TMUX"), socket+",")
	return engine{binary: binary, socket: socket, inside: inside}, nil
}

func (e engine) lock() (*os.File, error) {
	// tmux reserves <socket>.lock for its own server startup.
	file, err := os.OpenFile(e.socket+".startup-lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

func (e engine) environment() []string {
	env := os.Environ()
	if e.inside {
		return env
	}
	clean := env[:0]
	for _, setting := range env {
		if !strings.HasPrefix(setting, "TMUX=") && !strings.HasPrefix(setting, "TMUX_PANE=") {
			clean = append(clean, setting)
		}
	}
	return clean
}

func (e engine) command(args ...string) (string, error) {
	argv := append([]string{"-S", e.socket}, args...)
	cmd := exec.Command(e.binary, argv...)
	cmd.Env = e.environment()
	output, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return "", fmt.Errorf("%s: %w", strings.TrimSpace(string(exit.Stderr)), err)
		}
		return "", err
	}
	return strings.TrimSuffix(string(output), "\n"), nil
}

func (e engine) exec(args ...string) error {
	argv := append([]string{e.binary, "-N", "-S", e.socket}, args...)
	return syscall.Exec(e.binary, argv, e.environment())
}

func (e engine) attach(session string) error {
	if e.inside {
		return e.exec("switch-client", "-t", session)
	}
	return e.exec("attach-session", "-t", session)
}

func (e engine) sessionID(name string) (string, error) {
	output, err := e.command("-N", "display-message", "-p", "-t", "="+name+":", "-F", "#{session_id}")
	if err != nil {
		return "", err
	}
	if !sessionIDPattern.MatchString(output) {
		return "", fmt.Errorf("could not resolve session %q", name)
	}
	return output, nil
}

func (e engine) newSession(name, tmuxConf, theme string) (sessionID, initialPaneID string, err error) {
	var path string
	if theme != workspaceTheme || tmuxConf != "" {
		path, err = findTmuxConf(tmuxConf)
		if err != nil {
			return "", "", err
		}
	}
	bootstrap, err := bootstrapConfig(path, theme)
	if err != nil {
		return "", "", err
	}
	file, err := e.writeConfigFile(bootstrap)
	if err != nil {
		return "", "", err
	}
	defer os.Remove(file)
	cwd, err := os.Getwd()
	if err != nil {
		return "", "", err
	}
	// tmux expands formats in -c and recognizes trailing command delimiters in argv.
	cwd = tmuxArgument(strings.ReplaceAll(cwd, "#", "##"))
	created, createErr := e.command("-f", file, "new-session", "-dP", "-F", "#{session_id}:#{pane_id}", "-s", name, "-c", cwd)
	id, resolveErr := e.sessionID(name)
	if resolveErr != nil && createErr != nil {
		return "", "", createErr
	}
	// A session found after a failed creation may belong to another tmux client.
	if createdID, paneID, ok := strings.Cut(created, ":"); ok && createdID == id && paneIDPattern.MatchString(paneID) {
		return id, paneID, nil
	}
	return id, "", resolveErr
}

func (e engine) writeConfigFile(contents string) (string, error) {
	file, err := os.CreateTemp(filepath.Dir(e.socket), "amux-*.conf")
	if err != nil {
		return "", err
	}
	_, writeErr := file.WriteString(contents)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

func tmuxArgument(arg string) string {
	if strings.HasSuffix(arg, ";") {
		return strings.TrimSuffix(arg, ";") + `\;`
	}
	return arg
}

func bootstrapConfig(userConf, theme string) (string, error) {
	var result strings.Builder
	result.WriteString(tmuxDefaults)
	if theme == workspaceTheme {
		result.WriteString("\n" + workspaceConfig())
	} else if theme != "off" {
		left, right := "|", "|"
		if theme == "powerline" {
			left, right = "\ue0b0", "\ue0b2"
		}
		fmt.Fprintf(&result, `
set -g status-style 'fg=#a9b1d6,bg=#17212e'
set -g status-left-length 40
set -g status-right-length 40
set -g status-left '#[fg=#101720,bg=#7dcfff,bold] #S #[fg=#7dcfff,bg=#17212e,nobold]%s '
set -g status-right ' Chief #{?#{E:@harness_mux_chief_format},#{E:@harness_mux_chief_format},idle} #[fg=#7dcfff,bg=#17212e]%s#[fg=#101720,bg=#7dcfff,bold] %%H:%%M '
setw -g window-status-format ' #I:#W '
setw -g window-status-current-format '#[fg=#101720,bg=#bb9af7,bold] #I:#W #[default]'
`, left, right)
	}
	if userConf != "" && userConf != "/dev/null" {
		info, err := os.Stat(userConf)
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() || strings.ContainsAny(userConf, "\r\n") {
			return "", fmt.Errorf("invalid tmux configuration path %q", userConf)
		}
		glob := strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`, `]`, `\]`, `{`, `\{`, `}`, `\}`).Replace(userConf)
		quoted := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`).Replace(glob)
		fmt.Fprintf(&result, "source-file \"%s\"\n", quoted)
	}
	return result.String(), nil
}
