//go:build windows

package main

// Hotkeys: every button, mode and switch can have a global hotkey. This file
// has the hotkey type, the list of things a hotkey can do, and the Hotkeys
// window where they're set.

import (
	"fmt"
	"strings"
)

// Hotkey is a key plus modifiers, in the form RegisterHotKey takes.
type Hotkey struct {
	Mods uint32 `json:"mods"` // modControl | modAlt | modShift | modWin
	Key  uint32 `json:"key"`  // virtual-key code; 0 means no hotkey
}

// String names the hotkey, e.g. "Ctrl+Shift+F6"; "" if there's none.
func (k Hotkey) String() string {
	if k.Key == 0 {
		return ""
	}
	return modNames(k.Mods) + keyName(k.Key)
}

// modNames spells out modifiers as a prefix, e.g. "Ctrl+Shift+".
func modNames(mods uint32) string {
	var b strings.Builder
	for _, m := range []struct {
		bit  uint32
		name string
	}{{modControl, "Ctrl"}, {modAlt, "Alt"}, {modShift, "Shift"}, {modWin, "Win"}} {
		if mods&m.bit != 0 {
			b.WriteString(m.name + "+")
		}
	}
	return b.String()
}

var keyNames = map[uint32]string{
	0x03: "Break", 0x08: "Backspace", 0x09: "Tab", 0x0C: "Clear", 0x0D: "Enter", 0x13: "Pause",
	0x14: "Caps Lock", 0x1B: "Esc", 0x20: "Space", 0x21: "Page Up", 0x22: "Page Down", 0x23: "End",
	0x24: "Home", 0x25: "Left", 0x26: "Up", 0x27: "Right", 0x28: "Down", 0x2C: "Print Screen",
	0x2D: "Insert", 0x2E: "Delete", 0x5D: "Menu", 0x6A: "Num *", 0x6B: "Num +", 0x6D: "Num -",
	0x6E: "Num .", 0x6F: "Num /", 0x90: "Num Lock", 0x91: "Scroll Lock",
	0xA6: "Browser Back", 0xA7: "Browser Forward", 0xAD: "Mute", 0xAE: "Volume Down", 0xAF: "Volume Up",
	0xB0: "Next Track", 0xB1: "Previous Track", 0xB2: "Stop Media", 0xB3: "Play/Pause",
}

func keyName(vk uint32) string {
	switch {
	case vk >= 0x70 && vk <= 0x87:
		return fmt.Sprintf("F%d", vk-0x6F)
	case vk >= '0' && vk <= '9', vk >= 'A' && vk <= 'Z':
		return string(rune(vk))
	case vk >= 0x60 && vk <= 0x69:
		return fmt.Sprintf("Num %d", vk-0x60)
	}
	if n, ok := keyNames[vk]; ok {
		return n
	}
	// Punctuation keys differ between keyboard layouts; ask Windows.
	if c := mapVirtualKey(vk, mapvkVkToChar) & 0xFFFF; c > ' ' {
		return strings.ToUpper(string(rune(c)))
	}
	return fmt.Sprintf("Key %d", vk)
}

func isModifierKey(vk uint32) bool {
	return vk >= 0x10 && vk <= 0x12 || vk == 0x5B || vk == 0x5C || vk >= 0xA0 && vk <= 0xA5
}

// typingKey reports whether a key is used for typing, so taking it as a
// hotkey on its own would stop it from typing anywhere else.
func typingKey(vk uint32) bool {
	return vk >= '0' && vk <= '9' || vk >= 'A' && vk <= 'Z' || vk == 0x08 || vk == 0x09 || vk == 0x0D ||
		vk == 0x20 || vk >= 0xBA && vk <= 0xC0 || vk >= 0xDB && vk <= 0xDF || vk == 0xE2
}

// heldMods returns the modifier keys being held down right now. It reads the
// keyboard itself rather than this thread's view of it, which goes stale if
// a modifier was pressed or released while another window had the focus.
func heldMods() uint32 {
	down := func(vk uint32) bool { return getAsyncKeyState(vk)&0x8000 != 0 }
	var m uint32
	if down(0x11) {
		m |= modControl
	}
	if down(0x12) {
		m |= modAlt
	}
	if down(0x10) {
		m |= modShift
	}
	if down(0x5B) || down(0x5C) {
		m |= modWin
	}
	return m
}

// ---- what hotkeys can do ----

const (
	grpGeneral = iota
	grpMode
	grpOptions
	grpSpots
)

// action is something a hotkey can do: press one of the window's controls,
// or run a function of its own. The list is in group order.
type action struct {
	id    string // its key in the saved config
	name  string
	group int
	ctl   int          // the control it presses
	run   func(a *app) // or what it does instead
}

var actions []action

// Built in init, as the actions call code that uses the list itself.
func init() {
	actions = []action{
		{id: "startStop", name: "Start / stop", ctl: idStart},
		{id: "addAtMouse", name: "Add spot at the mouse", run: func(a *app) { a.addSpot(getCursorPos()) }},
		{id: "clickPointAtMouse", name: "Set click point at the mouse", run: func(a *app) {
			if i := a.targetSpot(); i >= 0 {
				a.setClickPoint(i, getCursorPos(), false)
			}
		}},
		{id: "addSpot", name: "Add spot (pick it)", ctl: idAdd},
		{id: "setClickPoint", name: "Set click point (pick it)", ctl: idSetClick},
		{id: "renameSpot", name: "Rename selected spot", ctl: idRename},
		{id: "removeSpot", name: "Remove selected spot", ctl: idRemove},
		{id: "clearSpots", name: "Clear all spots", ctl: idClear},
		{id: "cancelPick", name: "Cancel picking"}, // only active while picking

		{id: "modeOnChange", name: "On change", group: grpMode, ctl: idModeOnce},
		{id: "modeBurst", name: "Burst", group: grpMode, ctl: idModeBurst},
		{id: "modeTimer", name: "Timer", group: grpMode, ctl: idModeTimer},
		{id: "modeSequence", name: "Sequence", group: grpMode, ctl: idModeSeq},

		{id: "watchAgain", name: "Watch again after a click", group: grpOptions, ctl: idAutoRearm},
		{id: "nonActivating", name: "Non-activating click", group: grpOptions, ctl: idClickMethod},
		{id: "mouseBack", name: "Put the mouse back", group: grpOptions, ctl: idRestore},
		{id: "markers", name: "Show markers on screen", group: grpOptions, ctl: idMarkers},
		{id: "onTop", name: "Keep this window on top", group: grpOptions, ctl: idTopmost},
		{id: "theme", name: "Theme (Auto / Light / Dark)", group: grpOptions, ctl: idTheme},
	}
	for i := range maxSpots {
		actions = append(actions, action{id: fmt.Sprintf("spot%d", i+1), name: fmt.Sprintf("Spot %d", i+1), group: grpSpots,
			run: func(a *app) {
				if i < a.spotCount() {
					a.toggleSpot(i)
				}
			}})
	}
}

func defaultHotkeys() map[string]Hotkey {
	return map[string]Hotkey{
		"startStop":         {Key: vkF6},
		"addAtMouse":        {Key: vkF7},
		"clickPointAtMouse": {Key: vkF8},
		"cancelPick":        {Key: vkEscape},
	}
}

// hotkeyID is the RegisterHotKey id for an action.
func hotkeyID(actionID string) int {
	for i, act := range actions {
		if act.id == actionID {
			return i + 1
		}
	}
	return 0
}

// registerHotkeys turns on every hotkey that's set, except Cancel picking,
// which is only on while picking, and the ones that get in the way of typing
// a name.
func (a *app) registerHotkeys() {
	a.unregisterHotkeys()
	a.keyErr = map[string]bool{}
	for i, act := range actions {
		k := a.keys[act.id]
		if k.Key == 0 || act.id == "cancelPick" || a.pausedForNaming(k) {
			continue
		}
		if !registerHotKey(a.hwnd, i+1, k.Mods|modNoRepeat, k.Key) {
			a.keyErr[act.id] = true
		}
	}
}

func (a *app) unregisterHotkeys() {
	for i := range actions {
		unregisterHotKey(a.hwnd, i+1)
	}
}

// hotkeyFree reports whether k is free, rather than taken by another program.
func (a *app) hotkeyFree(k Hotkey) bool {
	const probe = 0xBFFF
	if !registerHotKey(a.hwnd, probe, k.Mods, k.Key) {
		return false
	}
	unregisterHotKey(a.hwnd, probe)
	return true
}

// keyFor names the hotkey set for an action, "" if none.
func (a *app) keyFor(actionID string) string { return a.keys[actionID].String() }

func (a *app) onHotkey(id int) {
	if id < 1 || id > len(actions) {
		return
	}
	act := actions[id-1]
	if a.pick != nil {
		// While picking, only cancelling works; Start / stop cancels too.
		if act.id == "cancelPick" || act.id == "startStop" {
			a.finishPick(false, POINT{}, false)
		}
		return
	}
	switch {
	case act.run != nil:
		act.run(a)
	case act.ctl != 0 && isWindowEnabled(a.h[act.ctl]):
		a.onCommand(act.ctl, bnClicked)
	}
}

// startHint says how to start, e.g. "Press F6 or Start."
func (a *app) startHint() string {
	if k := a.keyFor("startStop"); k != "" {
		return "Press " + k + " or Start."
	}
	return "Press Start."
}

// addHint says how to add a spot, e.g. "click Add spot, or point the mouse
// at it and press F7".
func (a *app) addHint() string {
	if k := a.keyFor("addAtMouse"); k != "" {
		return "click Add spot, or point the mouse at it and press " + k
	}
	return "click Add spot"
}

// ---- the Hotkeys window ----

const (
	keysClass   = "SpotClickerKeys"
	keysW       = 760
	keysH       = 624
	keysStyle   = wsCaption | wsSysMenu | wsClipChildren
	idKeysReset = 301
	idKeysDone  = 302
	idKeyBox    = 400 // + action index
)

var (
	rcKeysTitle = RECT{20, 14, 740, 40}
	rcKeysDesc  = RECT{20, 44, 740, 80}
	rcKeysReset = RECT{20, 578, 168, 606}
	rcKeysNote  = RECT{180, 572, 628, 612}
	rcKeysDone  = RECT{640, 578, 740, 606}
)

// keysWindow is the Hotkeys window. While it's open the hotkeys are off, so
// pressing one records it instead of running it.
type keysWindow struct {
	hwnd    uintptr
	widgets []*widget
	boxes   []*widget // by action
	capture int       // the action being recorded, -1 for none
	held    uint32    // modifiers held down while recording
	note    string    // a message at the bottom
	warn    bool
}

var keyGroups = []struct {
	title        string
	right, pairs bool
}{
	{"General", false, false},
	{"Switch mode", false, false},
	{"Switch options", true, false},
	{"Switch spots on / off", true, true},
}

type keyHead struct {
	title string
	r     RECT
}

type keyRow struct {
	action          int
	label, box, sep RECT // sep: a dividing line above the row, if any
}

// keysLayout places the Hotkeys window's sections and rows, in 96-DPI pixels:
// two columns of cards, one row per action (spots two to a row).
func keysLayout() (heads []keyHead, cards []RECT, rows []keyRow) {
	const top, colW, rowH = 88, 350, 30
	y := [2]int32{top, top}
	for g, kg := range keyGroups {
		col, x := 0, int32(20)
		if kg.right {
			col, x = 1, 390
		}
		heads = append(heads, keyHead{kg.title, RECT{x, y[col], x + colW, y[col] + 26}})
		var in []int
		for i, act := range actions {
			if act.group == g {
				in = append(in, i)
			}
		}
		per, boxW := 1, int32(136)
		if kg.pairs {
			per, boxW = 2, 92
		}
		n := int32((len(in) + per - 1) / per)
		card := RECT{x, y[col] + 30, x + colW, y[col] + 30 + 8 + n*rowH}
		cards = append(cards, card)
		cellW := int32(colW / per)
		for k, i := range in {
			r, c := int32(k/per), int32(k%per)
			cell := RECT{card.Left + c*cellW, card.Top + 4 + r*rowH, card.Left + (c+1)*cellW, card.Top + 4 + (r+1)*rowH}
			cy := (cell.Top + cell.Bottom) / 2
			box := RECT{cell.Right - 12 - boxW, cy - 13, cell.Right - 12, cy + 13}
			row := keyRow{action: i, label: RECT{cell.Left + 14, cell.Top, box.Left - 8, cell.Bottom}, box: box}
			if r > 0 && c == 0 {
				row.sep = RECT{card.Left + 14, cell.Top, card.Right - 14, cell.Top + 1}
			}
			rows = append(rows, row)
		}
		y[col] = card.Bottom + 14
	}
	return heads, cards, rows
}

func (a *app) openKeys() {
	if a.keysWin != nil {
		setForegroundWindow(a.keysWin.hwnd)
		return
	}
	if a.eng.Running() { // its hotkeys are about to go off; don't leave it running
		a.eng.Stop("")
		a.tick()
	}
	a.unregisterHotkeys()
	kw := &keysWindow{capture: -1, boxes: make([]*widget, len(actions))}
	a.keysWin = kw
	rc := RECT{0, 0, a.sc(keysW), a.sc(keysH)}
	adjustWindowRect(&rc, keysStyle, 0, a.dpi)
	w, h := rc.Right-rc.Left, rc.Bottom-rc.Top
	m := getWindowRect(a.hwnd)
	kw.hwnd = createWindow(0, keysClass, "Hotkeys", keysStyle, m.Left+(m.Right-m.Left-w)/2, m.Top+(m.Bottom-m.Top-h)/2, w, h, a.hwnd, 0, a.hinst)
	styleTitleBar(kw.hwnd, th.dark, th.bg, th.text, th.line)
	add := func(kind, id int, text string, r RECT) *widget {
		r = a.r(r)
		hwnd := createWindow(0, widgetClass, text, wsChild|wsVisible|wsTabStop, r.Left, r.Top, r.Right-r.Left, r.Bottom-r.Top, kw.hwnd, uintptr(id), a.hinst)
		wd := &widget{hwnd: hwnd, id: id, kind: kind, text: text}
		a.widgets[hwnd] = wd
		kw.widgets = append(kw.widgets, wd)
		return wd
	}
	_, _, rows := keysLayout()
	for _, r := range rows {
		kw.boxes[r.action] = add(wkKey, idKeyBox+r.action, "", r.box)
	}
	add(wkGhost, idKeysReset, "Reset to defaults", rcKeysReset)
	add(wkAccent, idKeysDone, "Done", rcKeysDone)
	enableWindow(a.hwnd, false) // like a dialog: finish here first
	showWindow(kw.hwnd, swShow)
}

func (a *app) closeKeys() {
	kw := a.keysWin
	if kw == nil {
		return
	}
	a.keysWin = nil
	enableWindow(a.hwnd, true) // before the window goes, so the main window gets activated
	destroyWindow(kw.hwnd)
	for _, w := range kw.widgets {
		delete(a.widgets, w.hwnd)
	}
	a.registerHotkeys()
	a.save()
	redrawAll(a.hwnd) // the hotkeys shown on the Start button and in the footer
	a.tick()
}

// recordKey starts (or, if it's already on, stops) recording a hotkey for action i.
func (a *app) recordKey(i int) {
	kw := a.keysWin
	if kw == nil {
		return
	}
	if kw.capture == i {
		a.stopRecording()
		return
	}
	a.stopRecording()
	kw.capture, kw.held = i, heldMods()
	setFocus(kw.boxes[i].hwnd)
	invalidate(kw.boxes[i].hwnd)
}

func (a *app) stopRecording() {
	if kw := a.keysWin; kw != nil && kw.capture >= 0 {
		invalidate(kw.boxes[kw.capture].hwnd)
		kw.capture = -1
	}
}

// setHotkey gives action i the hotkey k (none if k.Key is 0). An action that
// had the same keys loses them, and the note at the bottom says so.
func (a *app) setHotkey(i int, k Hotkey) {
	kw := a.keysWin
	a.stopRecording()
	var notes []string
	kw.warn = false
	if k.Key != 0 {
		for j, other := range actions {
			if j != i && a.keys[other.id] == k {
				a.keys[other.id] = Hotkey{}
				delete(a.keyErr, other.id)
				invalidate(kw.boxes[j].hwnd)
				notes = append(notes, fmt.Sprintf("%s was set for “%s”, so that one has none now.", k, other.name))
			}
		}
		switch {
		case !a.hotkeyFree(k):
			notes = append(notes, fmt.Sprintf("%s is taken by another program, so it won't work. Try other keys.", k))
			kw.warn = true
		case k.Mods == 0 && typingKey(k.Key):
			notes = append(notes, fmt.Sprintf("While Spot Clicker is open, %s won't type in other programs.", k))
		}
	}
	kw.note = strings.Join(notes, " ")
	a.keys[actions[i].id] = k
	a.keyErr[actions[i].id] = kw.warn
	invalidate(kw.boxes[i].hwnd)
	invalidateRect(kw.hwnd, a.r(rcKeysNote))
}

func (a *app) resetHotkeys() {
	kw := a.keysWin
	a.stopRecording()
	a.keys, a.keyErr = defaultHotkeys(), map[string]bool{}
	kw.note, kw.warn = "Back to the default hotkeys.", false
	redrawAll(kw.hwnd)
}

// keyBoxMsg handles the keyboard for a hotkey box while it records. It
// reports whether it handled msg.
func (a *app) keyBoxMsg(w *widget, msg uint32, wp uintptr) (uintptr, bool) {
	kw := a.keysWin
	if kw == nil || kw.capture != w.id-idKeyBox {
		return 0, false
	}
	switch msg {
	case wmGetDlgCode: // every key, Tab and Esc included, comes to us
		return dlgcWantAllKeys | dlgcWantChars, true
	case wmKeyDown, wmSysKeyDown:
		vk, mods := uint32(wp), heldMods()
		switch {
		case isModifierKey(vk):
			kw.held = mods
			invalidate(w.hwnd)
		case vk == vkEscape && mods == 0:
			a.stopRecording()
		case vk == vkBack && mods == 0:
			a.setHotkey(kw.capture, Hotkey{})
		default:
			a.setHotkey(kw.capture, Hotkey{Mods: mods, Key: vk})
		}
		return 0, true
	case wmKeyUp, wmSysKeyUp: // also keeps Alt from opening the window menu
		kw.held = heldMods()
		invalidate(w.hwnd)
		return 0, true
	case wmChar, wmSysChar:
		return 0, true
	case wmKillFocus:
		a.stopRecording()
	}
	return 0, false
}

func keysProc(hwnd, msg, wp, lp uintptr) uintptr {
	a := theApp
	switch uint32(msg) {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		var ps PAINTSTRUCT
		hdc := beginPaint(hwnd, &ps)
		rc := getClientRect(hwnd)
		buffered(hdc, rc, func(p *painter) { a.paintKeys(p, rc) })
		endPaint(hwnd, &ps)
		return 0
	case wmCommand: // Enter and Esc, from the dialog keyboard handling
		if id := loword(wp); id == idOK || id == idCancel {
			a.closeKeys()
		}
		return 0
	case wmLButtonDown:
		setFocus(hwnd) // a click on empty space stops recording
		return 0
	case wmClose:
		a.closeKeys()
		return 0
	}
	return defWindowProc(hwnd, msg, wp, lp)
}

func (a *app) paintKeys(p *painter, rc RECT) {
	p.fill(rc, th.bg)
	p.text("Hotkeys", a.r(rcKeysTitle), a.fontTitle, th.text, dtLeft|dtVCenter|dtSingleLine)
	p.text("Click a box, then press the keys you want. Hotkeys work in any window, even while your game has "+
		"the focus. Backspace clears a box, Esc cancels.", a.r(rcKeysDesc), a.fontSmall, th.muted, dtLeft|dtWordBreak)
	heads, cards, rows := keysLayout()
	for _, h := range heads {
		a.caps(p, h.title, a.r(h.r), th.muted, dtLeft)
	}
	for _, c := range cards {
		p.frame(a.r(c), a.sc(12), th.card, th.line)
	}
	for _, r := range rows {
		if r.sep != (RECT{}) {
			s := a.r(r.sep)
			p.fill(RECT{s.Left, s.Top, s.Right, s.Top + 1}, th.line)
		}
		p.text(actions[r.action].name, a.r(r.label), a.fontN, th.text, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
	}
	if kw := a.keysWin; kw != nil && kw.note != "" {
		col := th.muted
		if kw.warn {
			col = th.red
		}
		p.text(kw.note, a.r(rcKeysNote), a.fontSmall, col, dtLeft|dtVCenter|dtWordBreak)
	}
}

// paintKeyBox draws a hotkey box: its keys, "None", or what's being recorded.
func (a *app) paintKeyBox(p *painter, w *widget, rc RECT, hot bool) {
	i := w.id - idKeyBox
	kw := a.keysWin
	recording := kw != nil && kw.capture == i
	p.fill(rc, th.card)
	border := th.line
	switch {
	case recording:
		border = th.accent
	case hot:
		border = th.faint
	}
	p.frame(rc, a.sc(7), th.field, border)
	k := a.keys[actions[i].id]
	text, col := k.String(), th.text
	switch {
	case recording && kw.held != 0:
		text, col = modNames(kw.held)+"…", th.accent
	case recording:
		text, col = "Press keys…", th.accent
	case text == "":
		text, col = "None", th.faint
	case a.keyErr[actions[i].id]:
		col = th.red
	}
	p.text(text, inset(rc, a.sc(6), 0), a.fontN, col, dtCenter|dtVCenter|dtSingleLine|dtEndEllipsis)
}
