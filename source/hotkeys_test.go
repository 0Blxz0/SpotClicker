//go:build windows

package main

import "testing"

func TestHotkeyNames(t *testing.T) {
	for _, c := range []struct {
		k    Hotkey
		want string
	}{
		{Hotkey{}, ""},
		{Hotkey{Key: vkF6}, "F6"},
		{Hotkey{Mods: modControl | modShift, Key: vkF6}, "Ctrl+Shift+F6"},
		{Hotkey{Mods: modShift | modAlt | modControl | modWin, Key: 'A'}, "Ctrl+Alt+Shift+Win+A"},
		{Hotkey{Mods: modAlt, Key: 0x65}, "Alt+Num 5"},
		{Hotkey{Key: vkEscape}, "Esc"},
		{Hotkey{Mods: modWin, Key: 0x26}, "Win+Up"},
		{Hotkey{Key: '7'}, "7"},
	} {
		if got := c.k.String(); got != c.want {
			t.Errorf("%+v = %q, want %q", c.k, got, c.want)
		}
	}
}

func TestActions(t *testing.T) {
	seen := map[string]bool{}
	group := 0
	for _, act := range actions {
		if seen[act.id] {
			t.Errorf("action id %q is used twice", act.id)
		}
		seen[act.id] = true
		// The Hotkeys window and its tab order rely on this.
		if act.group < group {
			t.Errorf("action %q is out of group order", act.id)
		}
		group = act.group
		if act.ctl == 0 && act.run == nil && act.id != "cancelPick" {
			t.Errorf("action %q does nothing", act.id)
		}
	}
	for id := range defaultHotkeys() {
		if !seen[id] {
			t.Errorf("default hotkey for unknown action %q", id)
		}
	}
}

func TestConfigHotkeys(t *testing.T) {
	// A config from before hotkeys could be changed gets the old keys.
	c := parseConfig([]byte(`{"settings": {"mode": 2}, "spots": []}`))
	if c.Hotkeys["startStop"] != (Hotkey{Key: vkF6}) || c.Hotkeys["cancelPick"] != (Hotkey{Key: vkEscape}) {
		t.Fatalf("old config hotkeys = %v, want the defaults", c.Hotkeys)
	}
	// A cleared default stays cleared; a new one is kept.
	c = parseConfig([]byte(`{"hotkeys": {"startStop": {"mods": 0, "key": 0}, "spot1": {"mods": 2, "key": 49}}}`))
	if k := c.Hotkeys["startStop"]; k.Key != 0 {
		t.Errorf("cleared Start / stop came back as %v", k)
	}
	if k := c.Hotkeys["spot1"]; k.String() != "Ctrl+1" {
		t.Errorf("spot 1 hotkey = %q, want Ctrl+1", k)
	}
	if k := c.Hotkeys["addAtMouse"]; k.Key != vkF7 {
		t.Errorf("unmentioned Add at mouse = %v, want F7", k)
	}
}
