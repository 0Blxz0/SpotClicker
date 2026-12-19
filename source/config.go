//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
)

type spotConfig struct {
	WatchX int32 `json:"watchX"`
	WatchY int32 `json:"watchY"`
	ClickX int32 `json:"clickX"`
	ClickY int32 `json:"clickY"`
	Same   bool  `json:"clickSameSpot"`
	Off    bool  `json:"off,omitempty"` // switched off in the list
}

type config struct {
	Settings Settings     `json:"settings"`
	Spots    []spotConfig `json:"spots"`
	WindowX  *int32       `json:"windowX,omitempty"`
	WindowY  *int32       `json:"windowY,omitempty"`
}

func configPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "SpotClicker", "config.json")
}

func loadConfig() config {
	c := config{Settings: defaultSettings()}
	data, err := os.ReadFile(configPath())
	if err != nil {
		return c
	}
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF")) // a byte-order mark, if Notepad saved it
	if json.Unmarshal(data, &c) != nil {
		return config{Settings: defaultSettings()}
	}
	c.Settings = c.Settings.sanitized()
	return c
}

func saveConfig(c config) {
	p := configPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return
	}
	tmp := p + ".tmp"
	if os.WriteFile(tmp, data, 0o644) == nil {
		os.Rename(tmp, p)
	}
}
