//go:build windows

// Spot Clicker: watches chosen points on the screen and clicks the moment
// their color changes, or clicks them on a timer.
package main

import (
	"fmt"
	"math"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func init() { runtime.LockOSThread() } // the UI must stay on the main thread

const (
	idAdd           = 101
	idSetClick      = 102
	idRemove        = 103
	idClear         = 104
	idTheme         = 105
	idKeys          = 106
	idRename        = 107
	idModeOnce      = 110
	idModeBurst     = 111
	idBurstSecs     = 112
	idBurstInterval = 113
	idModeTimer     = 114
	idTimerInterval = 115
	idModeSeq       = 116
	idSeqClicks     = 117
	idSeqInterval   = 118
	idSeqDelay      = 119
	idTol           = 120
	idAutoRearm     = 121
	idRearmMs       = 122
	idRestore       = 123
	idMarkers       = 124
	idTopmost       = 125
	idPoll          = 126
	idClickMethod   = 127
	idStart         = 130

	timerUI         = 1
	timerZoom       = 2
	wmEngineStopped = wmApp + 1
	wmPickDone      = wmApp + 2

	mainClass   = "SpotClickerMain"
	listClass   = "SpotClickerList"
	widgetClass = "SpotClickerWidget"
	zoomClass   = "SpotClickerZoom"
	bannerClass = "SpotClickerBanner"
	markerClass = "SpotClickerMarker"

	clientW   = 956
	clientH   = 624
	maxSpots  = 10
	listHeadH = 30
	listRowH  = 32
	listRows  = 10

	mainStyle = wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox | wsClipChildren
)

// tabModes maps the mode picker's tabs to the modes they choose.
var tabModes = map[int]Mode{idModeOnce: ModeOnce, idModeBurst: ModeBurst, idModeTimer: ModeTimer, idModeSeq: ModeSequence}

var modeInfo = [...]struct{ tab, desc, note string }{
	ModeOnce:  {"On change", "Clicks once each time a spot changes color. Press Start while the spots show their normal color.", ""},
	ModeBurst: {"Burst", "Keeps clicking for a while after a spot changes color, then goes back to watching.", ""},
	ModeTimer: {"Timer", "A plain auto-clicker: every spot that's on clicks at the same time, on a timer. Ignores color.",
		"Doesn't read the screen, so it's the lightest mode on your PC."},
	ModeSequence: {"Sequence", "Spots take turns: one spot clicks, then the next, and round again. Ignores color.", ""},
}

// field is a row of settings: a label (and a hint under it) on the left; on
// the right, an optional switch, a number box and the number's unit.
type field struct {
	label, hint string
	sw          int // id of the switch before the box, 0 = none
	box         int // id of the number box
	unit        string
}

var (
	fTol        = &field{label: "Change threshold", hint: "Lower is more sensitive (0–255)", box: idTol}
	fRearm      = &field{label: "Watch again after", hint: "Off: fire once per Start", sw: idAutoRearm, box: idRearmMs, unit: "ms"}
	fBurstSecs  = &field{label: "Keep clicking for", hint: "After the color changes", box: idBurstSecs, unit: "s"}
	fBurstEvery = &field{label: "One click every", box: idBurstInterval, unit: "ms"}
	fTimer      = &field{label: "Click every", hint: "All spots that are on, together", box: idTimerInterval, unit: "ms"}
	fSeqClicks  = &field{label: "Clicks per spot", hint: "Then it moves to the next spot", box: idSeqClicks}
	fSeqEvery   = &field{label: "Time between clicks", hint: "On the same spot", box: idSeqInterval, unit: "ms"}
	fSeqDelay   = &field{label: "Delay before next spot", hint: "Pause between one spot and the next", box: idSeqDelay, unit: "ms"}
	fPoll       = &field{label: "Check the screen every", hint: "0 = nonstop, uses more CPU", box: idPoll, unit: "ms"}

	// allFields, in tab order.
	allFields = []*field{fBurstSecs, fBurstEvery, fTimer, fSeqClicks, fSeqEvery, fSeqDelay, fTol, fRearm, fPoll}

	// modeFields lists the rows the mode card shows for each mode. The screen
	// check rate lives in the options card, as both color modes use it.
	modeFields = [...][]*field{
		ModeOnce:     {fTol, fRearm},
		ModeBurst:    {fBurstSecs, fBurstEvery, fTol, fRearm},
		ModeTimer:    {fTimer},
		ModeSequence: {fSeqClicks, fSeqEvery, fSeqDelay},
	}

	optionRows = []struct {
		id          int
		label, hint string
	}{
		{idClickMethod, "Non-activating click", "Don't switch windows (test it in your game)"},
		{idRestore, "Put the mouse back", "Return the cursor after every click"},
		{idMarkers, "Show markers on screen", "Rings on spots, crosses on click points"},
		{idTopmost, "Keep this window on top", "Stay above other windows"},
	}
)

// ctl is a child window and where it goes, in 96-DPI pixels.
type ctl struct {
	hwnd       uintptr
	x, y, w, h int32
	box        bool // a number box: the edit control sits centered inside x, y, w, h
	field      bool // part of a settings row, positioned by placeFields
}

type spotView struct {
	Name            string
	Watch, Click    POINT
	Same, On        bool
	Base, Now       RGB
	HasBase, HasNow bool
	Label           string
	Color           uint32
	Clicks          int
}

type app struct {
	hinst uintptr
	hwnd  uintptr
	list  uintptr
	dpi   int

	fontN, fontB, fontBig, fontTitle, fontSmall, fontSmallB, fontCaps uintptr
	fieldBrush, logo                                                  uintptr
	editH                                                             int32

	ctls    []*ctl
	h       map[int]uintptr
	c       map[int]*ctl
	widgets map[uintptr]*widget
	edits   map[uintptr]bool

	status, stats, pillText string
	warn                    bool
	pillColor               uint32
	focusBox                int  // id of the number box being typed in
	kbCues                  bool // show focus rings: the keyboard was used last

	eng     *Engine
	set     Settings
	ready   bool
	running bool

	selected      int
	scroll        int
	listHot       int  // list row under the mouse, -1 for none
	listHotSwitch bool // the mouse is on that row's switch
	view          []spotView

	nameBox   uintptr // the edit control for a spot's name
	naming    *Spot   // the spot being renamed, nil for none
	namingRow int     // and its place in the list

	pick     *picker
	markers  []*marker
	markerBy map[uintptr]*marker
	preview  *sampler

	keys    map[string]Hotkey // by action id
	keyErr  map[string]bool   // actions whose hotkey another program has
	keysWin *keysWindow       // the Hotkeys window, while it's open

	rateAt    time.Time
	rateScans uint64
	rate      float64
}

var theApp *app

// sc scales a 96-DPI layout value to the window's current DPI.
func (a *app) sc(v int32) int32 {
	return int32(math.Round(float64(v) * float64(a.dpi) / 96))
}

func main() {
	enableDPIAwareness()
	startGdiplus()
	cfg := loadConfig()
	a := &app{
		hinst:    moduleHandle(),
		set:      cfg.Settings,
		h:        map[int]uintptr{},
		c:        map[int]*ctl{},
		widgets:  map[uintptr]*widget{},
		edits:    map[uintptr]bool{},
		markerBy: map[uintptr]*marker{},
		keys:     cfg.Hotkeys,
		selected: -1,
		listHot:  -1,
	}
	theApp = a
	a.eng = &Engine{set: a.set}
	for _, s := range cfg.Spots {
		a.eng.spots = append(a.eng.spots, &Spot{
			Name: s.Name, Watch: POINT{s.WatchX, s.WatchY}, Click: POINT{s.ClickX, s.ClickY}, Same: s.Same, Enabled: !s.Off,
		})
	}
	if len(a.eng.spots) > 0 {
		a.selected = 0
	}
	a.eng.onStop = func() { postMessage(a.hwnd, wmEngineStopped, 0, 0) }

	icon := loadIconNamed(a.hinst, "APP")
	regClass(mainClass, wndProc, 0, loadCursor(idcArrow), 0, icon)
	regClass(listClass, listProc, csDblClks, loadCursor(idcArrow), 0, 0)
	regClass(widgetClass, widgetProc, 0, loadCursor(idcArrow), 0, 0)
	regClass(keysClass, keysProc, 0, loadCursor(idcArrow), 0, icon)
	regClass(zoomClass, zoomProc, 0, loadCursor(idcArrow), 0, 0)
	regClass(bannerClass, bannerProc, 0, loadCursor(idcArrow), 0, 0)
	regClass(markerClass, markerProc, 0, loadCursor(idcArrow), 0, 0)

	cwDefault := int32(-0x80000000)
	a.hwnd = createWindow(0, mainClass, "Spot Clicker", mainStyle, cwDefault, cwDefault, 900, 700, 0, 0, a.hinst)
	a.dpi = windowDPI(a.hwnd)
	a.pickTheme()
	a.createFonts()
	a.createControls()
	a.layout()
	a.resizeWindow()
	if cfg.WindowX != nil && cfg.WindowY != nil {
		vs := virtualScreen()
		x, y := *cfg.WindowX, *cfg.WindowY
		if x >= vs.Left && y >= vs.Top && x < vs.Right-a.sc(100) && y < vs.Bottom-a.sc(60) {
			// The window used to be narrower. If it was saved near the right
			// edge, bring it back in so its close button stays on the screen.
			r, wa := getWindowRect(a.hwnd), monitorWorkArea(POINT{x, y})
			if over := x + r.Right - r.Left - wa.Right; over > 0 && over <= a.sc(112) {
				x = max(wa.Left, x-over)
			}
			setWindowPos(a.hwnd, 0, x, y, 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
		}
	}
	a.applyTopmost()
	a.registerHotkeys()
	a.preview = newSampler()
	a.ready = true
	a.applySettings()
	a.updateButtons()
	a.rebuildMarkers()
	a.tick()
	setTimer(a.hwnd, timerUI, 100)
	showWindow(a.hwnd, swShow)

	var m MSG
	for getMessage(&m) > 0 {
		switch {
		case m.Message == wmKeyDown && (m.WParam == vkTab || m.WParam >= 0x25 && m.WParam <= 0x28): // tab, arrows
			a.setKbCues(true)
		case m.Message == wmLButtonDown:
			a.setKbCues(false)
		}
		if a.keysWin != nil && isDialogMessage(a.keysWin.hwnd, &m) || isDialogMessage(a.hwnd, &m) {
			continue
		}
		translateMessage(&m)
		dispatchMessage(&m)
	}
}

func regClass(name string, proc func(hwnd, msg, wp, lp uintptr) uintptr, style uint32, cursor, brush, icon uintptr) {
	wc := WNDCLASSEXW{
		Style:         style,
		LpfnWndProc:   syscall.NewCallback(proc),
		HInstance:     theApp.hinst,
		HCursor:       cursor,
		HbrBackground: brush,
		HIcon:         icon,
		HIconSm:       icon,
		LpszClassName: utf16(name),
	}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	registerClass(&wc)
}

// pickTheme chooses the light or dark colors and styles the title bar to match.
func (a *app) pickTheme() {
	dark := a.set.Theme == ThemeDark || a.set.Theme == ThemeAuto && systemUsesDarkMode()
	th = &lightTheme
	if dark {
		th = &darkTheme
	}
	if a.fieldBrush != 0 {
		deleteObject(a.fieldBrush)
	}
	a.fieldBrush = createSolidBrush(th.field)
	for _, w := range []uintptr{a.hwnd, a.keysHwnd()} {
		if w != 0 {
			styleTitleBar(w, th.dark, th.bg, th.text, th.line)
			redrawAll(w)
		}
	}
}

func (a *app) keysHwnd() uintptr {
	if a.keysWin == nil {
		return 0
	}
	return a.keysWin.hwnd
}

// firstFont returns the first of the named fonts that Windows has.
func firstFont(faces ...string) string {
	for _, f := range faces {
		if fontExists(f) {
			return f
		}
	}
	return faces[len(faces)-1]
}

func (a *app) createFonts() {
	for _, f := range []uintptr{a.fontN, a.fontB, a.fontBig, a.fontTitle, a.fontSmall, a.fontSmallB, a.fontCaps} {
		if f != 0 {
			deleteObject(f)
		}
	}
	// Windows 11's Segoe UI Variable where there is one. GDI knows its
	// semibold styles by these (cut short) family names.
	regular := firstFont("Segoe UI Variable Text", "Segoe UI")
	semibold := firstFont("Segoe UI Variable Text Semibold", "Segoe UI Semibold", "Segoe UI")
	display := firstFont("Segoe UI Variable Display Semib", "Segoe UI Semibold", "Segoe UI")
	pt := func(p float64) int32 { return -int32(math.Round(p * float64(a.dpi) / 72)) }
	a.fontN = createFont(pt(9), fwNormal, regular)
	a.fontB = createFont(pt(9), fwSemiBold, semibold)
	a.fontBig = createFont(pt(11), fwSemiBold, semibold)
	a.fontTitle = createFont(pt(15), fwSemiBold, display)
	a.fontSmall = createFont(pt(8), fwNormal, regular)
	a.fontSmallB = createFont(pt(8), fwSemiBold, semibold)
	a.fontCaps = createFont(pt(7.5), fwSemiBold, semibold)
	if a.logo != 0 {
		destroyIcon(a.logo)
	}
	a.logo = loadIconSized(a.hinst, "APP", a.sc(rcIcon.Right-rcIcon.Left))
}

func (a *app) addCtl(class, text string, style uint32, id int, r RECT) *ctl {
	hwnd := createWindow(0, class, text, wsChild|wsVisible|style, 0, 0, 0, 0, a.hwnd, uintptr(id), a.hinst)
	c := &ctl{hwnd: hwnd, x: r.Left, y: r.Top, w: r.Right - r.Left, h: r.Bottom - r.Top}
	a.ctls = append(a.ctls, c)
	if id > 0 {
		a.h[id], a.c[id] = hwnd, c
	}
	return c
}

func (a *app) addWidget(kind, id int, text string, r RECT) *widget {
	c := a.addCtl(widgetClass, text, wsTabStop, id, r)
	w := &widget{hwnd: c.hwnd, id: id, kind: kind, text: text}
	a.widgets[c.hwnd] = w
	return w
}

// Controls are created in tab order: the spots column, then the settings.
func (a *app) createControls() {
	a.addWidget(wkGhost, idRename, "Rename", RECT{120, 65, 196, 93})
	a.addWidget(wkGhost, idSetClick, "Set click point", RECT{204, 65, 312, 93})
	a.addWidget(wkGhost, idRemove, "Remove", RECT{320, 65, 396, 93})
	a.addWidget(wkGhost, idClear, "Clear all", RECT{404, 65, 480, 93})
	a.addWidget(wkAccent, idAdd, "+  Add spot", RECT{488, 65, 584, 93})
	a.list = a.addCtl(listClass, "", wsTabStop|wsClipChildren, 0, rcList).hwnd
	a.createNameBox()
	a.addWidget(wkStart, idStart, "", rcStart)

	tabs := []int{idModeOnce, idModeBurst, idModeTimer, idModeSeq}
	in := inset(rcTabs, 3, 3)
	for i, id := range tabs {
		m := tabModes[id]
		x0 := in.Left + int32(i)*(in.Right-in.Left)/int32(len(tabs))
		x1 := in.Left + int32(i+1)*(in.Right-in.Left)/int32(len(tabs))
		w := a.addWidget(wkTab, id, modeInfo[m].tab, RECT{x0, in.Top, x1, in.Bottom})
		w.on = func() bool { return a.set.Mode == m }
	}
	nums := a.numbers()
	for _, f := range allFields {
		if f.sw != 0 {
			w := a.addWidget(wkSwitch, f.sw, "", RECT{})
			w.on = a.isOn(f.sw)
			a.c[f.sw].field = true
		}
		c := a.addCtl("EDIT", strconv.Itoa(*nums[f.box]), esNumber|esAutoHScroll|esCenter|wsTabStop, f.box, RECT{})
		c.box, c.field = true, true
		a.edits[c.hwnd] = true
	}
	for i, o := range optionRows {
		y := int32(optSwitchTop + i*optRowH)
		w := a.addWidget(wkSwitchRow, o.id, o.label, RECT{608, y, 932, y + optRowH})
		w.hint, w.on = o.hint, a.isOn(o.id)
	}
	a.addWidget(wkKeys, idKeys, "Hotkeys", rcKeysBtn)
	a.addWidget(wkTheme, idTheme, "", rcTheme)
}

// isOn returns a function reporting whether a settings switch is on.
func (a *app) isOn(id int) func() bool {
	return func() bool {
		switch id {
		case idAutoRearm:
			return a.set.AutoRearm
		case idRestore:
			return a.set.RestoreMouse
		case idClickMethod:
			return a.set.ClickMethod == ClickNoActivate
		case idMarkers:
			return a.set.ShowMarkers
		case idTopmost:
			return a.set.TopMost
		}
		return false
	}
}

// numbers maps each number box to the setting it edits.
func (a *app) numbers() map[int]*int {
	s := &a.set
	return map[int]*int{
		idBurstSecs: &s.BurstSeconds, idBurstInterval: &s.BurstInterval, idTimerInterval: &s.TimerInterval,
		idSeqClicks: &s.SeqClicks, idSeqInterval: &s.SeqInterval, idSeqDelay: &s.SeqDelay,
		idTol: &s.Tolerance, idRearmMs: &s.RearmDelay, idPoll: &s.PollMs,
	}
}

func (a *app) layout() {
	a.editH = a.textHeight(a.fontN)
	sendMessage(a.nameBox, wmSetFont, a.fontN, 0)
	sendMessage(a.nameBox, emSetMargins, 3, 0) // both sides 0, so the name stays put when it opens
	for _, c := range a.ctls {
		sendMessage(c.hwnd, wmSetFont, a.fontN, 0)
		if !c.field {
			a.place(c)
		}
	}
	a.placeFields()
}

// placeFields puts the switches and number boxes of the settings rows where
// the current mode shows them, and hides the ones it doesn't use.
func (a *app) placeFields() {
	shown := map[int]bool{}
	put := func(f *field, row RECT) {
		box, sw := fieldParts(f, row)
		a.setRect(f.box, box)
		shown[f.box] = true
		if f.sw != 0 {
			a.setRect(f.sw, sw)
			shown[f.sw] = true
		}
	}
	for i, f := range modeFields[a.set.Mode] {
		put(f, modeRow(i))
	}
	put(fPoll, rcPollRow)
	for _, f := range allFields {
		for _, id := range []int{f.sw, f.box} {
			switch {
			case id == 0:
			case shown[id]:
				a.place(a.c[id])
				showWindow(a.h[id], swShowNA)
			default:
				showWindow(a.h[id], swHide)
			}
		}
	}
}

func (a *app) setRect(id int, r RECT) {
	c := a.c[id]
	c.x, c.y, c.w, c.h = r.Left, r.Top, r.Right-r.Left, r.Bottom-r.Top
}

func (a *app) place(c *ctl) {
	x, y, w, h := a.sc(c.x), a.sc(c.y), a.sc(c.w), a.sc(c.h)
	if c.box { // one line of text, centered in the drawn box
		x, w = x+a.sc(6), w-a.sc(12)
		y, h = y+(h-a.editH)/2, a.editH
	}
	moveWindow(c.hwnd, x, y, w, h)
}

func (a *app) textHeight(font uintptr) int32 {
	hdc := getDC(0)
	defer releaseDC(0, hdc)
	old := selectObject(hdc, font)
	defer selectObject(hdc, old)
	_, h := textExtent(hdc, "0")
	return h
}

func (a *app) resizeWindow() {
	rc := RECT{0, 0, a.sc(clientW), a.sc(clientH)}
	adjustWindowRect(&rc, mainStyle, 0, a.dpi)
	setWindowPos(a.hwnd, 0, 0, 0, rc.Right-rc.Left, rc.Bottom-rc.Top, swpNoMove|swpNoZOrder|swpNoActivate)
}

// setKbCues turns focus rings on when the keyboard is used, off on a click.
func (a *app) setKbCues(on bool) {
	if a.kbCues == on {
		return
	}
	a.kbCues = on
	if f := getFocus(); f != 0 {
		invalidate(f)
	}
}

func (a *app) num(id, def int) int {
	v, err := strconv.Atoi(strings.TrimSpace(getWindowText(a.h[id])))
	if err != nil {
		return def
	}
	return v
}

// readSettings takes the numbers from the boxes.
func (a *app) readSettings() {
	if !a.ready {
		return
	}
	for id, v := range a.numbers() {
		*v = a.num(id, *v)
	}
	a.applySettings()
}

func (a *app) applySettings() {
	a.set = a.set.sanitized()
	a.eng.SetSettings(a.set)
	enableWindow(a.h[idPoll], a.set.Mode.readsColor())
}

// showSanitized puts clamped values back into the boxes (e.g. 0 seconds -> 1).
func (a *app) showSanitized() {
	for id, v := range a.numbers() {
		if a.num(id, -1) != *v {
			setWindowText(a.h[id], strconv.Itoa(*v))
		}
	}
}

func (a *app) applyTopmost() {
	after := hwndNoTopmost
	if a.set.TopMost {
		after = hwndTopmost
	}
	setWindowPos(a.hwnd, after, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
}

func (a *app) save() {
	c := config{Settings: a.set, Hotkeys: map[string]Hotkey{}}
	for _, act := range actions { // cleared ones too, so the defaults don't come back
		c.Hotkeys[act.id] = a.keys[act.id]
	}
	a.eng.mu.Lock()
	for _, s := range a.eng.spots {
		c.Spots = append(c.Spots, spotConfig{s.Watch.X, s.Watch.Y, s.Click.X, s.Click.Y, s.Same, !s.Enabled, s.Name})
	}
	a.eng.mu.Unlock()
	if a.hwnd != 0 && !isIconic(a.hwnd) && a.pick == nil {
		r := getWindowRect(a.hwnd)
		c.WindowX, c.WindowY = &r.Left, &r.Top
	}
	saveConfig(c)
}

// ---- spots ----

func (a *app) spotCount() int {
	a.eng.mu.Lock()
	defer a.eng.mu.Unlock()
	return len(a.eng.spots)
}

func (a *app) enabledCount() int {
	a.eng.mu.Lock()
	defer a.eng.mu.Unlock()
	n := 0
	for _, s := range a.eng.spots {
		if s.Enabled {
			n++
		}
	}
	return n
}

func (a *app) addSpot(pt POINT) {
	e := a.eng
	e.mu.Lock()
	if len(e.spots) >= maxSpots {
		e.mu.Unlock()
		messageBox(a.hwnd, fmt.Sprintf("You can watch up to %d spots.", maxSpots), "Spot Clicker", mbOK|mbIconWarning)
		return
	}
	s := &Spot{Watch: pt, Click: pt, Same: true, Enabled: true}
	e.armSpot(s, 300*time.Millisecond) // give the picker overlay time to vanish
	e.spots = append(e.spots, s)
	a.selected = len(e.spots) - 1
	e.mu.Unlock()
	a.spotsChanged()
}

// targetSpot is the spot "Set click point" applies to.
func (a *app) targetSpot() int {
	n := a.spotCount()
	if a.selected >= 0 && a.selected < n {
		return a.selected
	}
	if n == 1 {
		return 0
	}
	return -1
}

func (a *app) setClickPoint(i int, pt POINT, sameAsWatch bool) {
	e := a.eng
	e.mu.Lock()
	if i >= 0 && i < len(e.spots) {
		s := e.spots[i]
		s.Click = pt
		s.Same = sameAsWatch || pt == s.Watch
		if s.Same {
			s.Click = s.Watch
		}
	}
	e.mu.Unlock()
	a.spotsChanged()
}

// toggleSpot switches spot i on or off.
func (a *app) toggleSpot(i int) {
	e := a.eng
	e.mu.Lock()
	if i >= 0 && i < len(e.spots) {
		e.SetEnabled(i, !e.spots[i].Enabled)
	}
	e.mu.Unlock()
	a.spotsChanged()
}

func (a *app) removeSelected() {
	e := a.eng
	e.mu.Lock()
	if a.selected >= 0 && a.selected < len(e.spots) {
		e.Remove(a.selected)
		if a.selected >= len(e.spots) {
			a.selected = len(e.spots) - 1
		}
	}
	e.mu.Unlock()
	a.spotsChanged()
}

func (a *app) clearSpots() {
	a.eng.mu.Lock()
	a.eng.spots, a.eng.seq = nil, nil
	a.eng.mu.Unlock()
	a.selected = -1
	a.spotsChanged()
}

func (a *app) spotsChanged() {
	a.finishRename(true)
	n := a.spotCount()
	if a.selected >= n {
		a.selected = n - 1
	}
	a.scrollToSelected()
	a.scroll = max(0, min(a.scroll, n-listRows))
	a.tick()
	a.rebuildMarkers()
	a.updateButtons()
	invalidate(a.hwnd) // the spot count in the heading
	a.save()
}

// selectionChanged keeps the selection visible without saving.
func (a *app) selectionChanged() {
	a.finishRename(true)
	a.scrollToSelected()
	invalidate(a.list)
	a.updateButtons()
}

func (a *app) scrollToSelected() {
	if a.selected < 0 {
		return
	}
	if a.selected < a.scroll {
		a.scroll = a.selected
	} else if a.selected >= a.scroll+listRows {
		a.scroll = a.selected - listRows + 1
	}
}

// updateButtons greys out the spot buttons that have nothing to act on.
func (a *app) updateButtons() {
	n := a.spotCount()
	enableWindow(a.h[idSetClick], a.targetSpot() >= 0)
	enableWindow(a.h[idRename], a.selected >= 0 && a.selected < n)
	enableWindow(a.h[idRemove], a.selected >= 0 && a.selected < n)
	enableWindow(a.h[idClear], n > 0)
	enableWindow(a.h[idAdd], n < maxSpots)
}

// ---- running ----

func (a *app) toggle() {
	if a.pick != nil {
		return
	}
	if a.eng.Running() {
		a.eng.Stop("")
	} else {
		if a.spotCount() == 0 {
			messageBox(a.hwnd, "Add at least one spot first.\n\nTo add one, "+a.addHint()+".", "Spot Clicker", mbOK|mbIconWarning)
			return
		}
		if a.enabledCount() == 0 {
			messageBox(a.hwnd, "Every spot is switched off.\n\nSwitch at least one on in the list.", "Spot Clicker", mbOK|mbIconWarning)
			return
		}
		a.readSettings()
		a.showSanitized()
		a.rateAt, a.rateScans, a.rate = time.Now(), 0, 0
		a.eng.Start()
		a.save()
	}
	a.tick()
}

func (a *app) snapshot() (views []spotView, st Stats, running bool, msg string) {
	e := a.eng
	e.mu.Lock()
	defer e.mu.Unlock()
	now := time.Now()
	for _, s := range e.spots {
		v := spotView{Name: s.Name, Watch: s.Watch, Click: s.clickPoint(), Same: s.Same, On: s.Enabled, Now: s.now, HasNow: s.hasNow, Clicks: s.clicks}
		taking := false // it's this spot's turn in sequence mode
		switch s.state {
		case StStopped:
			v.Label, v.Color = "Ready", th.muted
			if !s.Enabled {
				v.Label, v.Color = "Off", th.faint
			}
		case StOff:
			v.Label, v.Color = "Off", th.faint
		case StArming:
			v.Label, v.Color = "Getting ready", th.amber
			if s.clicks > 0 {
				v.Label = "Re-arming"
			}
		case StWatching:
			v.Label, v.Color = "Watching", th.green
			v.Base, v.HasBase = s.base, true
		case StBursting:
			left := int(math.Ceil(s.until.Sub(now).Seconds()))
			v.Label, v.Color = fmt.Sprintf("Clicking %ds", max(left, 0)), th.red
			v.Base, v.HasBase = s.base, true
		case StDone:
			v.Label, v.Color = "Done", th.blue
			v.Base, v.HasBase = s.base, true
		case StTicking:
			v.Label, v.Color = "Clicking", th.red
		case StQueued:
			v.Label, v.Color = "Waiting", th.muted
			if s == e.seq {
				taking = true
				v.Label, v.Color = "Up next", th.amber
				if e.seqDone > 0 {
					v.Label, v.Color = fmt.Sprintf("Clicking %d/%d", e.seqDone, e.set.SeqClicks), th.red
				}
			}
		}
		if s.state != StBursting && s.state != StTicking && !taking && !s.lastClick.IsZero() && now.Sub(s.lastClick) < 700*time.Millisecond {
			v.Label, v.Color = "Clicked!", th.red
		}
		views = append(views, v)
	}
	return views, e.stats, e.running, e.stopMsg
}

func (a *app) tick() {
	if !a.ready {
		return
	}
	if !a.eng.Running() && a.pick == nil {
		// Live preview of each spot's color while stopped.
		a.eng.mu.Lock()
		for _, s := range a.eng.spots {
			s.now, s.hasNow = a.preview.at(s.Watch.X, s.Watch.Y), true
		}
		a.eng.mu.Unlock()
	}
	views, st, running, msg := a.snapshot()
	a.view = views
	invalidate(a.list)
	a.updateMarkers(views)
	if running != a.running {
		a.running = running
		invalidate(a.h[idStart])
	}
	a.updateStatus(views, st, running, msg)
}

// coveredSpot returns a switched-on spot that this window is on top of, or -1.
func (a *app) coveredSpot(views []spotView) int {
	if isIconic(a.hwnd) || a.pick != nil {
		return -1
	}
	r := getWindowRect(a.hwnd)
	for i, v := range views {
		if v.On && v.Watch.X >= r.Left && v.Watch.X < r.Right && v.Watch.Y >= r.Top && v.Watch.Y < r.Bottom {
			return i
		}
	}
	return -1
}

func (a *app) updateStatus(views []spotView, st Stats, running bool, msg string) {
	var status, stats string
	warn := false
	on := 0
	for _, v := range views {
		if v.On {
			on++
		}
	}
	plural := func(k int, word string) string {
		if k == 1 {
			return fmt.Sprintf("%d %s", k, word)
		}
		return fmt.Sprintf("%d %ss", k, word)
	}
	mode := a.set.Mode
	clicks := plural(st.TotalClicks, "click")
	switch covered := a.coveredSpot(views); {
	case covered >= 0:
		status, warn = spotTitle(views[covered].Name, covered)+" is under this window. Move the window off your spots.", true
	case running && mode == ModeTimer:
		status = fmt.Sprintf("Auto-clicking %s.  %s so far.", plural(on, "spot"), clicks)
	case running && mode == ModeSequence:
		status = fmt.Sprintf("Taking turns between %s.  %s so far.", plural(on, "spot"), clicks)
	case running:
		status = fmt.Sprintf("Watching %s.  %s so far.", plural(on, "spot"), clicks)
	case msg != "":
		status, warn = msg, true
	case len(views) == 0:
		status = "Add a spot to watch: " + a.addHint() + "."
	case on == 0:
		status = "Every spot is switched off. Switch one on in the list."
	case on < len(views):
		status = fmt.Sprintf("Ready with %d of %d spots on. %s", on, len(views), a.startHint())
	default:
		status = fmt.Sprintf("Ready with %s. %s", plural(on, "spot"), a.startHint())
	}
	method := "normal click"
	if a.set.ClickMethod == ClickNoActivate {
		method = "non-activating click"
	}
	var taken []string // hotkeys another program has
	for _, act := range actions {
		if a.keyErr[act.id] {
			taken = append(taken, a.keyFor(act.id))
		}
	}
	switch {
	case running && mode == ModeTimer:
		stats = fmt.Sprintf("Clicking every %d ms  ·  %s", a.set.TimerInterval, method)
	case running && mode == ModeSequence:
		stats = fmt.Sprintf("%s per spot, %d ms apart  ·  %d ms before the next spot  ·  %s",
			plural(a.set.SeqClicks, "click"), a.set.SeqInterval, a.set.SeqDelay, method)
	case running:
		if now := time.Now(); now.Sub(a.rateAt) >= time.Second {
			a.rate = float64(st.Scans-a.rateScans) / now.Sub(a.rateAt).Seconds()
			a.rateAt, a.rateScans = now, st.Scans
		}
		stats = fmt.Sprintf("Screen check: %.2f ms for all spots  ·  %.0f checks per second", float64(st.ScanAvg.Microseconds())/1000, a.rate)
		if st.LastReact > 0 {
			stats += fmt.Sprintf("  ·  Last reaction: %.2f ms", float64(st.LastReact.Microseconds())/1000)
		}
	case len(taken) > 0:
		stats = "Another program has " + strings.Join(taken, ", ") + ", so they don't work here. Change them in Hotkeys."
	}
	pill, pillCol := "Ready", th.muted
	switch {
	case running:
		pill, pillCol = "Running", th.green
	case msg != "":
		pill, pillCol = "Stopped", th.red
	}

	if status != a.status || warn != a.warn || stats != a.stats {
		a.status, a.warn, a.stats = status, warn, stats
		invalidateRect(a.hwnd, a.r(RECT{rcStatus.Left, rcStatus.Top, rcStats.Right, rcStats.Bottom}))
	}
	if pill != a.pillText || pillCol != a.pillColor {
		a.pillText, a.pillColor = pill, pillCol
		invalidateRect(a.hwnd, a.r(rcPill))
	}
}

// ---- window procedures ----

func wndProc(hwnd, msg, wp, lp uintptr) uintptr {
	a := theApp
	switch uint32(msg) {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		var ps PAINTSTRUCT
		hdc := beginPaint(hwnd, &ps)
		rc := getClientRect(hwnd)
		buffered(hdc, rc, func(p *painter) { a.paintMain(p, rc, ps.RcPaint) })
		endPaint(hwnd, &ps)
		return 0
	case wmCommand:
		a.onCommand(int(loword(wp)), hiword(wp))
		return 0
	case wmCtlColorEdit, wmCtlColorStatic:
		if a.edits[lp] {
			col := th.text
			if !isWindowEnabled(lp) {
				col = th.faint
			}
			setTextColor(wp, col)
			setBkColor(wp, th.field)
			return a.fieldBrush
		}
	case wmLButtonDown:
		setFocus(hwnd) // a click on empty space leaves the number boxes
		return 0
	case wmSettingChange, wmThemeChanged:
		if a.set.Theme == ThemeAuto && systemUsesDarkMode() != th.dark {
			a.pickTheme()
		}
	case wmTimer:
		if wp == timerZoom {
			a.updateZoom()
		} else {
			a.tick()
		}
		return 0
	case wmPickDone:
		a.onPickClick(wp)
		return 0
	case wmEngineStopped:
		a.tick()
		return 0
	case wmHotKey:
		a.onHotkey(int(wp))
		return 0
	case wmDpiChanged:
		a.closeKeys() // it's laid out for the old size
		a.finishRename(true)
		a.dpi = int(loword(wp))
		a.createFonts()
		a.layout()
		r := (*RECT)(unsafe.Pointer(lp))
		setWindowPos(hwnd, 0, r.Left, r.Top, r.Right-r.Left, r.Bottom-r.Top, swpNoZOrder|swpNoActivate)
		a.resizeWindow()
		a.rebuildMarkers()
		redrawAll(hwnd)
		return 0
	case wmClose:
		a.eng.Stop("")
		a.finishRename(true)
		a.save()
		destroyWindow(hwnd)
		return 0
	case wmDestroy:
		a.unregisterHotkeys()
		a.destroyMarkers()
		postQuitMessage(0)
		return 0
	}
	return defWindowProc(hwnd, msg, wp, lp)
}

func (a *app) onCommand(id int, code uint32) {
	if !a.ready {
		return
	}
	if c := a.c[id]; c != nil && c.box {
		switch code {
		case enChange:
			a.readSettings()
		case enSetFocus:
			a.focusBox = id
			a.invalidateBox(c)
		case enKillFocus:
			if a.focusBox == id {
				a.focusBox = 0
			}
			a.invalidateBox(c)
		}
		return
	}
	if code != bnClicked {
		return
	}
	switch {
	case id >= idKeyBox && id < idKeyBox+len(actions):
		a.recordKey(id - idKeyBox)
		return
	case id == idKeysReset:
		a.resetHotkeys()
		return
	case id == idKeysDone:
		a.closeKeys()
		return
	}
	switch id {
	case idKeys:
		a.openKeys()
	case idAdd:
		a.startPick(pickAddSpot, -1)
	case idSetClick:
		if i := a.targetSpot(); i >= 0 {
			a.startPick(pickClickPoint, i)
		}
	case idOK, idCancel: // Enter and Esc, from the dialog keyboard handling
		a.finishRename(id == idOK)
	case idRename:
		a.startRename(a.selected)
	case idRemove:
		a.removeSelected()
	case idClear:
		if a.spotCount() > 0 && messageBox(a.hwnd, "Remove all spots?", "Spot Clicker", mbYesNo|mbIconWarning) == idYes {
			a.clearSpots()
		}
	case idModeOnce, idModeBurst, idModeTimer, idModeSeq:
		if a.set.Mode != tabModes[id] {
			a.set.Mode = tabModes[id]
			a.applySettings()
			a.placeFields()
			redrawAll(a.hwnd)
		}
	case idAutoRearm:
		a.set.AutoRearm = !a.set.AutoRearm
		a.applySettings()
	case idRestore:
		a.set.RestoreMouse = !a.set.RestoreMouse
		a.applySettings()
	case idClickMethod:
		if a.set.ClickMethod == ClickNoActivate {
			a.set.ClickMethod = ClickHardware
		} else {
			a.set.ClickMethod = ClickNoActivate
		}
		a.applySettings()
	case idMarkers:
		a.set.ShowMarkers = !a.set.ShowMarkers
		a.applySettings()
		a.rebuildMarkers()
	case idTopmost:
		a.set.TopMost = !a.set.TopMost
		a.applySettings()
		a.applyTopmost()
	case idTheme:
		a.set.Theme = (a.set.Theme + 1) % 3
		a.applySettings()
		a.pickTheme()
	case idStart:
		a.toggle()
	}
	if w := a.widgets[a.h[id]]; w != nil {
		invalidate(w.hwnd)
	}
}

// invalidateBox redraws the frame around a number box, which shows the focus.
func (a *app) invalidateBox(c *ctl) {
	invalidateRect(a.hwnd, inset(a.r(RECT{c.x, c.y, c.x + c.w, c.y + c.h}), -2, -2))
}

// ---- spot list ----

func listProc(hwnd, msg, wp, lp uintptr) uintptr {
	a := theApp
	switch uint32(msg) {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		var ps PAINTSTRUCT
		hdc := beginPaint(hwnd, &ps)
		rc := getClientRect(hwnd)
		buffered(hdc, rc, func(p *painter) { a.paintList(p, rc) })
		endPaint(hwnd, &ps)
		return 0
	case wmGetDlgCode: // we handle the arrow keys and Space ourselves
		return dlgcWantArrows | dlgcWantChars
	case wmSetFocus, wmKillFocus:
		invalidate(hwnd)
	case wmMouseMove:
		row, onSwitch := a.listHit(lp)
		if row != a.listHot || onSwitch != a.listHotSwitch {
			a.listHot, a.listHotSwitch = row, onSwitch
			invalidate(hwnd)
		}
		trackMouseLeave(hwnd)
		return 0
	case wmMouseLeave:
		a.listHot, a.listHotSwitch = -1, false
		invalidate(hwnd)
		return 0
	case wmLButtonDown, wmLButtonDblClk:
		setFocus(hwnd)
		if row, onSwitch := a.listHit(lp); row >= 0 {
			a.selected = row
			switch {
			case onSwitch: // both clicks of a double-click count
				a.toggleSpot(row)
			case uint32(msg) == wmLButtonDblClk:
				a.startRename(row)
			default:
				a.selectionChanged()
			}
		}
		return 0
	case wmCommand:
		if lp == a.nameBox && hiword(wp) == enKillFocus {
			a.finishRename(true)
		}
		return 0
	case wmCtlColorEdit:
		setTextColor(wp, th.text)
		setBkColor(wp, th.field)
		return a.fieldBrush
	case wmMouseWheel:
		a.finishRename(true) // its row is about to move
		delta := int(int16(hiword(wp)))
		a.scroll = max(0, min(a.scroll-delta/120, len(a.view)-listRows))
		invalidate(hwnd)
		return 0
	case wmKeyDown:
		switch wp {
		case vkF2:
			a.startRename(a.selected)
		case vkDelete:
			a.removeSelected()
		case vkSpace:
			if a.selected >= 0 {
				a.toggleSpot(a.selected)
			}
		case vkUp:
			if a.selected > 0 {
				a.selected--
				a.selectionChanged()
			}
		case vkDown:
			if a.selected < len(a.view)-1 {
				a.selected++
				a.selectionChanged()
			}
		}
		return 0
	}
	return defWindowProc(hwnd, msg, wp, lp)
}

// listHit finds the list row at a mouse position (-1 for none) and whether
// the mouse is on that row's on/off switch.
func (a *app) listHit(lp uintptr) (int, bool) {
	x, y := int32(int16(loword(lp))), int32(int16(hiword(lp)))
	if y < a.sc(listHeadH) {
		return -1, false
	}
	row := int((y-a.sc(listHeadH))/a.sc(listRowH)) + a.scroll
	if row >= len(a.view) || row >= a.scroll+listRows {
		return -1, false
	}
	return row, a.overListSwitch(x)
}
