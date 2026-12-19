//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
)

type spotConfig struct {
	WatchX int32  `json:"watchX"`
	WatchY int32  `json:"watchY"`
	ClickX int32  `json:"clickX"`
	ClickY int32  `json:"clickY"`
	Same   bool   `json:"clickSameSpot"`
	Off    bool   `json:"off,omitempty"` // switched off in the list
	Name   string `json:"name,omitempty"`
}

type config struct {
	Settings Settings          `json:"settings"`
	Spots    []spotConfig      `json:"spots"`
	Hotkeys  map[string]Hotkey `json:"hotkeys"` // by action id; Key 0 = cleared
	WindowX  *int32            `json:"windowX,omitempty"`
	WindowY  *int32            `json:"windowY,omitempty"`
}

func defaultConfig() config {
	return config{Settings: defaultSettings(), Hotkeys: defaultHotkeys()}
}

func configPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "SpotClicker", "config.json")
}

func loadConfig() config {
	data, err := os.ReadFile(configPath())
	if err != nil {
		return defaultConfig()
	}
	return parseConfig(data)
}

// parseConfig reads a saved config. Anything it leaves out keeps its
// default, including the hotkeys of configs saved before there were more.
func parseConfig(data []byte) config {
	c := defaultConfig()
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF")) // a byte-order mark, if Notepad saved it
	if json.Unmarshal(data, &c) != nil {
		return defaultConfig()
	}
	if c.Hotkeys == nil { // "hotkeys": null
		c.Hotkeys = defaultHotkeys()
	}
	c.Settings = c.Settings.sanitized()
	for i := range c.Spots {
		c.Spots[i].Name = cleanName(c.Spots[i].Name)
	}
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
