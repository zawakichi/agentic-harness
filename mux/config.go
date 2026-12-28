package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const workspaceTheme = "amux"

type config struct {
	Theme      string `json:"theme"`
	HarnessDir string `json:"harness_dir"`
	Chief      struct {
		Command []string `json:"command"`
	} `json:"chief"`
}

func loadConfig(path string) (config, error) {
	if path != "" {
		return readConfig(path)
	}
	dir, err := configHome()
	if err != nil {
		return config{}, err
	}
	for _, name := range []string{"amux", "harness-mux"} {
		cfg, err := readConfig(filepath.Join(dir, name, "config.json"))
		if !errors.Is(err, os.ErrNotExist) {
			return cfg, err
		}
	}
	return config{Theme: workspaceTheme}, nil
}

func readConfig(path string) (config, error) {
	file, err := os.Open(path)
	if err != nil {
		return config{}, err
	}
	defer file.Close()

	cfg := &config{Theme: workspaceTheme}
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return config{}, fmt.Errorf("read %s: %w", path, err)
	}
	if cfg == nil {
		return config{}, fmt.Errorf("%s must contain a JSON object", path)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return config{}, fmt.Errorf("%s must contain a single JSON object", path)
	}
	switch cfg.Theme {
	case workspaceTheme, "ascii", "powerline", "off":
	default:
		return config{}, fmt.Errorf("%s: theme must be amux, ascii, powerline or off", path)
	}
	return *cfg, nil
}

func configHome() (string, error) {
	if dir := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(dir) {
		return dir, nil
	}
	dir, err := os.UserHomeDir()
	return filepath.Join(dir, ".config"), err
}

func findTmuxConf(path string) (string, error) {
	if path != "" {
		return filepath.Abs(path)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	xdg, err := configHome()
	if err != nil {
		return "", err
	}
	for _, candidate := range []string{filepath.Join(home, ".tmux.conf"), filepath.Join(xdg, "tmux", "tmux.conf"), filepath.Join(home, ".config", "tmux", "tmux.conf")} {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	return "", nil
}
