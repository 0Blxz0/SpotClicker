//go:build windows

package main

// Spot names, and the text box in the list that edits them.

import (
	"fmt"
	"strings"
	"unicode"
)

const maxNameLen = 40

// cleanName tidies up a typed or saved name: one line, no stray spaces, not
// too long.
func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxNameLen {
		s = strings.TrimSpace(string(r[:maxNameLen]))
	}
	return s
}

// spotTitle is what to call spot i: its name, or "Spot 1" if it has none.
func spotTitle(name string, i int) string {
	if name == "" {
		return fmt.Sprintf("Spot %d", i+1)
	}
	return name
}

// titleAt looks spot i up and returns what to call it.
func (a *app) titleAt(i int) string {
	a.eng.mu.Lock()
	defer a.eng.mu.Unlock()
	if i < 0 || i >= len(a.eng.spots) {
		return spotTitle("", i)
	}
	return spotTitle(a.eng.spots[i].Name, i)
}

// createNameBox makes the box that edits a name. It belongs to the list and
// stays hidden until it's needed.
func (a *app) createNameBox() {
	a.nameBox = createWindow(0, "EDIT", "", wsChild|esAutoHScroll, 0, 0, 0, 0, a.list, 0, a.hinst)
	sendMessage(a.nameBox, emSetLimitText, maxNameLen, 0)
}

// startRename opens the name box on spot i. Enter, or leaving the box, saves
// the name; Esc doesn't.
func (a *app) startRename(i int) {
	a.finishRename(true)
	if i < 0 || i >= a.spotCount() {
		return
	}
	if isIconic(a.hwnd) { // a hotkey can get us here from any window
		showWindow(a.hwnd, swRestore)
	}
	setForegroundWindow(a.hwnd)
	a.selected = i
	a.selectionChanged()

	a.eng.mu.Lock()
	s := a.eng.spots[i]
	name := s.Name
	a.eng.mu.Unlock()
	a.naming, a.namingRow = s, i
	a.registerHotkeys() // pauses the ones that would swallow what's typed

	setWindowText(a.nameBox, name)
	sendMessage(a.nameBox, emSetSel, 0, ^uintptr(0))
	r := a.nameFrame(a.namingRow)
	moveWindow(a.nameBox, r.Left+a.sc(6), r.Top+(r.Bottom-r.Top-a.editH)/2, r.Right-r.Left-a.sc(12), a.editH)
	showWindow(a.nameBox, swShow)
	setFocus(a.nameBox)
	invalidate(a.list)
}

// finishRename closes the name box, if it's open, and saves the name if asked.
func (a *app) finishRename(save bool) {
	s := a.naming
	if s == nil {
		return
	}
	a.naming = nil // first: hiding the box takes its focus, which calls this again
	changed := false
	if save {
		name := cleanName(getWindowText(a.nameBox))
		a.eng.mu.Lock()
		changed = s.Name != name
		s.Name = name
		a.eng.mu.Unlock()
	}
	if getFocus() == a.nameBox {
		setFocus(a.list)
	}
	showWindow(a.nameBox, swHide)
	a.registerHotkeys()
	a.tick()
	if changed {
		a.save()
	}
}

// pausedForNaming reports whether hotkey k is off because a name is being
// typed and k is one of the keys used for that.
func (a *app) pausedForNaming(k Hotkey) bool {
	return a.naming != nil && k.Mods&^modShift == 0 &&
		(typingKey(k.Key) || k.Key >= 0x21 && k.Key <= 0x2E || k.Key >= 0x60 && k.Key <= 0x6F) // arrows, Delete..., number pad
}

// nameFrame is the box drawn around the name being edited in row i, in list
// pixels.
func (a *app) nameFrame(i int) RECT {
	c := listCols[colName]
	top := a.sc(listHeadH) + int32(i-a.scroll)*a.sc(listRowH)
	return RECT{a.sc(c.x - 6), top + a.sc(4), a.sc(c.x + c.w), top + a.sc(listRowH-4)}
}
