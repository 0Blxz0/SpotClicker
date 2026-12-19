//go:build windows

package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"":                              "",
		"   ":                           "",
		"Left account":                  "Left account",
		"  Left \t account\r\n":         "Left account",
		"a\x00b":                        "a b",
		"红包 🧧":                          "红包 🧧",
		strings.Repeat("é", 60):         strings.Repeat("é", maxNameLen),
		strings.Repeat("x", 39) + " yz": strings.Repeat("x", 39),
	} {
		if got := cleanName(in); got != want {
			t.Errorf("cleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSpotTitle(t *testing.T) {
	if got := spotTitle("", 2); got != "Spot 3" {
		t.Errorf("unnamed third spot = %q, want Spot 3", got)
	}
	if got := spotTitle("Bank", 2); got != "Bank" {
		t.Errorf("named spot = %q, want Bank", got)
	}
}

func TestConfigNames(t *testing.T) {
	// A config from before spots had names still loads.
	c := parseConfig([]byte(`{"spots": [{"watchX": 5, "watchY": 6, "clickSameSpot": true}, {"watchX": 7, "name": " Right\naccount "}]}`))
	if len(c.Spots) != 2 || c.Spots[0].Name != "" || c.Spots[0].WatchX != 5 {
		t.Fatalf("spots = %+v", c.Spots)
	}
	if got := c.Spots[1].Name; got != "Right account" {
		t.Errorf("name = %q, want it tidied to Right account", got)
	}
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if got := parseConfig(data).Spots[1].Name; got != "Right account" {
		t.Errorf("name after saving = %q, want Right account", got)
	}
}

func TestPausedForNaming(t *testing.T) {
	a := &app{}
	one := Hotkey{Key: '1'}
	if a.pausedForNaming(one) {
		t.Error("1 is paused when no name is being typed")
	}
	a.naming = &Spot{}
	for _, c := range []struct {
		k    Hotkey
		want bool
	}{
		{one, true},
		{Hotkey{Mods: modShift, Key: 'A'}, true},
		{Hotkey{Key: 0x61}, true}, // number pad 1
		{Hotkey{Key: vkDelete}, true},
		{Hotkey{Key: vkF6}, false},
		{Hotkey{Mods: modControl, Key: '1'}, false},
	} {
		if got := a.pausedForNaming(c.k); got != c.want {
			t.Errorf("%s paused = %v, want %v", c.k, got, c.want)
		}
	}
}
