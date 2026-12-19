//go:build windows

// Spot Clicker: watches chosen points on the screen and clicks the moment
// their color changes.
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
	idModeOnce      = 110
	idModeBurst     = 111
	idBurstSecs     = 112
	idBurstInterval = 113
	idModeTimer     = 114
	idTimerInterval = 115
	idTol           = 120
	idAutoRearm     = 121
	idRearmMs       = 122
	idRestore       = 123
	idMarkers       = 124
	idTopmost       = 125
	idPoll          = 126
	idClickMethod   = 127
	idStart         = 130

	hkToggle  = 1
	hkAdd     = 2
	hkClickPt = 3
	hkEsc     = 4

	timerUI         = 1
	timerZoom       = 2
	wmEngineStopped = wmApp + 1
	wmPickDone      = wmApp + 2

	mainClass   = "SpotClickerMain"
	listClass   = "SpotClickerList"
	zoomClass   = "SpotClickerZoom"
	bannerClass = "SpotClickerBanner"
	markerClass = "SpotClickerMarker"

	clientW   = 560
	clientH   = 726
	maxSpots  = 10
	listHeadH = 24
	listRowH  = 26
	listRows  = 5
	listFootH = 18

	mainStyle = wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox | wsClipChildren
)

var (
	colBg     = rgb(255, 255, 255)
	colText   = rgb(31, 41, 55)
	colMuted  = rgb(107, 114, 128)
	colBorder = rgb(229, 231, 235)
	colHead   = rgb(249, 250, 251)
	colSel    = rgb(224, 236, 255)
	colGreen  = rgb(22, 163, 74)
	colRed    = rgb(220, 38, 38)
	colAmber  = rgb(217, 119, 6)
	colGray   = rgb(107, 114, 128)
	colBlue   = rgb(37, 99, 235)
)

type ctl struct {
	hwnd       uintptr
	x, y, w, h int32
	font       *uintptr
}

type spotView struct {
	Watch, Click    POINT
	Same            bool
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

	fontN, fontB, fontBig, fontSmall, fontSmallB uintptr
	bgBrush                                      uintptr

	ctls                      []ctl
	h                         map[int]uintptr
	lblStatus, lblStats, hint uintptr
	statusWarn                bool

	eng     *Engine
	set     Settings
	ready   bool
	running bool

	selected int
	scroll   int
	view     []spotView

	pick     *picker
	markers  []*marker
	markerBy map[uintptr]*marker
	preview  *sampler

	hotkeyErr []string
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
	cfg := loadConfig()
	a := &app{
		hinst:    moduleHandle(),
		set:      cfg.Settings,
		h:        map[int]uintptr{},
		markerBy: map[uintptr]*marker{},
		selected: -1,
		bgBrush:  createSolidBrush(colBg),
	}
	theApp = a
	a.eng = &Engine{set: a.set}
	for _, s := range cfg.Spots {
		a.eng.spots = append(a.eng.spots, &Spot{
			Watch: POINT{s.WatchX, s.WatchY}, Click: POINT{s.ClickX, s.ClickY}, Same: s.Same,
		})
	}
	if len(a.eng.spots) > 0 {
		a.selected = 0
	}
	a.eng.onStop = func() { postMessage(a.hwnd, wmEngineStopped, 0, 0) }

	icon := loadIconNamed(a.hinst, "APP")
	regClass(mainClass, wndProc, loadCursor(idcArrow), a.bgBrush, icon)
	regClass(listClass, listProc, loadCursor(idcArrow), 0, 0)
	regClass(zoomClass, zoomProc, loadCursor(idcArrow), 0, 0)
	regClass(bannerClass, bannerProc, loadCursor(idcArrow), 0, 0)
	regClass(markerClass, markerProc, loadCursor(idcArrow), 0, 0)

	cwDefault := int32(-0x80000000)
	a.hwnd = createWindow(0, mainClass, "Spot Clicker", mainStyle, cwDefault, cwDefault, 600, 700, 0, 0, a.hinst)
	a.dpi = windowDPI(a.hwnd)
	a.createFonts()
	a.createControls()
	a.layout()
	a.resizeWindow()
	if cfg.WindowX != nil && cfg.WindowY != nil {
		vs := virtualScreen()
		x, y := *cfg.WindowX, *cfg.WindowY
		if x >= vs.Left && y >= vs.Top && x < vs.Right-a.sc(100) && y < vs.Bottom-a.sc(60) {
			setWindowPos(a.hwnd, 0, x, y, 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
		}
	}
	a.applyTopmost()
	a.registerHotkeys()
	a.preview = newSampler()
	a.ready = true
	a.rebuildMarkers()
	a.tick()
	setTimer(a.hwnd, timerUI, 100)
	showWindow(a.hwnd, swShow)

	var m MSG
	for getMessage(&m) > 0 {
		if isDialogMessage(a.hwnd, &m) {
			continue
		}
		translateMessage(&m)
		dispatchMessage(&m)
	}
}

func regClass(name string, proc func(hwnd, msg, wp, lp uintptr) uintptr, cursor, brush, icon uintptr) {
	wc := WNDCLASSEXW{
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

func (a *app) createFonts() {
	for _, f := range []uintptr{a.fontN, a.fontB, a.fontBig, a.fontSmall, a.fontSmallB} {
		if f != 0 {
			deleteObject(f)
		}
	}
	pt := func(p int) int32 { return -int32(math.Round(float64(p) * float64(a.dpi) / 72)) }
	a.fontN = createFont(pt(9), fwNormal, "Segoe UI")
	a.fontB = createFont(pt(9), fwSemiBold, "Segoe UI")
	a.fontBig = createFont(pt(11), fwSemiBold, "Segoe UI")
	a.fontSmall = createFont(pt(8), fwNormal, "Segoe UI")
	a.fontSmallB = createFont(pt(8), fwSemiBold, "Segoe UI")
}

func (a *app) add(class, text string, style, ex uint32, id int, x, y, w, h int32, font *uintptr) uintptr {
	hwnd := createWindow(ex, class, text, wsChild|wsVisible|style, 0, 0, 0, 0, a.hwnd, uintptr(id), a.hinst)
	a.ctls = append(a.ctls, ctl{hwnd, x, y, w, h, font})
	if id > 0 {
		a.h[id] = hwnd
	}
	return hwnd
}

func (a *app) createControls() {
	s := a.set
	btn := func(id int, text string, x, w int32) {
		a.add("BUTTON", text, bsPushButton|wsTabStop, 0, id, x, 12, w, 30, &a.fontN)
	}
	label := func(text string, x, y, w int32, font *uintptr) uintptr {
		return a.add("STATIC", text, ssNoPrefix, 0, 0, x, y, w, 20, font)
	}
	edit := func(id, val int, x, y, w int32) {
		a.add("EDIT", strconv.Itoa(val), esNumber|esAutoHScroll|wsTabStop, wsExClientEdge, id, x, y, w, 24, &a.fontN)
	}
	check := func(id int, text string, on bool, x, y, w int32) {
		hw := a.add("BUTTON", text, bsAutoCheckbox|wsTabStop, 0, id, x, y, w, 22, &a.fontN)
		setCheck(hw, on)
	}
	radio := func(id int, text string, on bool, x, y, w int32) {
		hw := a.add("BUTTON", text, bsRadioButton|wsTabStop, 0, id, x, y, w, 22, &a.fontN)
		setCheck(hw, on)
	}

	btn(idAdd, "Add spot", 14, 104)
	btn(idSetClick, "Set click point", 124, 120)
	btn(idRemove, "Remove", 250, 80)
	btn(idClear, "Clear all", 336, 80)

	a.list = a.add(listClass, "", wsTabStop, 0, 0, 14, 50, 532, listHeadH+listRows*listRowH+listFootH, &a.fontN)

	label("What to do when you press Start", 14, 236, 532, &a.fontB)
	radio(idModeOnce, "Click once when the spot's color changes", s.Mode == ModeOnce, 26, 260, 500)
	radio(idModeBurst, "Click for", s.Mode == ModeBurst, 26, 286, 74)
	edit(idBurstSecs, s.BurstSeconds, 102, 285, 40)
	label("s after it changes, one every", 148, 289, 168, &a.fontN)
	edit(idBurstInterval, s.BurstInterval, 318, 285, 50)
	label("ms", 374, 289, 30, &a.fontN)
	radio(idModeTimer, "Just click every", s.Mode == ModeTimer, 26, 312, 112)
	edit(idTimerInterval, s.TimerInterval, 140, 311, 50)
	label("ms   (plain auto-clicker, ignores color)", 196, 315, 330, &a.fontN)

	label("Settings", 14, 350, 532, &a.fontB)
	check(idClickMethod, "Non-activating click: don't switch windows  (test it works in your game)", s.ClickMethod == ClickNoActivate, 26, 375, 520)
	label("Trigger when the color changes by more than", 26, 406, 262, &a.fontN)
	edit(idTol, s.Tolerance, 290, 402, 46)
	label("(0-255, lower = more sensitive)", 342, 406, 204, &a.fontN)
	check(idAutoRearm, "After clicking, watch again in", s.AutoRearm, 26, 433, 196)
	edit(idRearmMs, s.RearmDelay, 224, 432, 58)
	label("ms   (off: each spot fires once per Start)", 288, 436, 258, &a.fontN)
	check(idRestore, "Put the mouse back where it was after each click", s.RestoreMouse, 26, 461, 420)
	check(idMarkers, "Show markers on screen", s.ShowMarkers, 26, 487, 220)
	check(idTopmost, "Keep this window on top", s.TopMost, 262, 487, 240)
	label("Check the screen every", 26, 518, 148, &a.fontN)
	edit(idPoll, s.PollMs, 176, 514, 46)
	label("ms   (0 = as fast as possible, uses more CPU)", 228, 518, 318, &a.fontN)

	a.add("BUTTON", "", bsOwnerDraw|wsTabStop, 0, idStart, 14, 554, 532, 46, &a.fontBig)

	a.lblStatus = label("", 14, 612, 532, &a.fontN)
	a.lblStats = label("", 14, 634, 532, &a.fontSmall)
	a.hint = a.add("STATIC", "", ssNoPrefix, 0, 0, 14, 662, 532, 52, &a.fontSmall)

	a.updateModeEnables()
}

// updateModeEnables greys out the controls that don't apply to the chosen mode,
// so it's clear which numbers matter.
func (a *app) updateModeEnables() {
	m := a.set.Mode
	color := m.readsColor()
	enableWindow(a.h[idBurstSecs], m == ModeBurst)
	enableWindow(a.h[idBurstInterval], m == ModeBurst)
	enableWindow(a.h[idTimerInterval], m == ModeTimer)
	enableWindow(a.h[idTol], color)
	enableWindow(a.h[idAutoRearm], color)
	enableWindow(a.h[idRearmMs], color)
	enableWindow(a.h[idPoll], color)
}

func (a *app) layout() {
	for _, c := range a.ctls {
		moveWindow(c.hwnd, a.sc(c.x), a.sc(c.y), a.sc(c.w), a.sc(c.h))
		sendMessage(c.hwnd, wmSetFont, *c.font, 1)
	}
}

func (a *app) resizeWindow() {
	rc := RECT{0, 0, a.sc(clientW), a.sc(clientH)}
	adjustWindowRect(&rc, mainStyle, 0, a.dpi)
	setWindowPos(a.hwnd, 0, 0, 0, rc.Right-rc.Left, rc.Bottom-rc.Top, swpNoMove|swpNoZOrder|swpNoActivate)
}

func setCheck(hwnd uintptr, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	sendMessage(hwnd, bmSetCheck, v, 0)
}

func (a *app) checked(id int) bool { return sendMessage(a.h[id], bmGetCheck, 0, 0) == 1 }

func (a *app) num(id, def int) int {
	v, err := strconv.Atoi(strings.TrimSpace(getWindowText(a.h[id])))
	if err != nil {
		return def
	}
	return v
}

func (a *app) readSettings() {
	if !a.ready {
		return
	}
	s := a.set
	s.Mode = ModeOnce
	if a.checked(idModeBurst) {
		s.Mode = ModeBurst
	} else if a.checked(idModeTimer) {
		s.Mode = ModeTimer
	}
	s.BurstSeconds = a.num(idBurstSecs, s.BurstSeconds)
	s.BurstInterval = a.num(idBurstInterval, s.BurstInterval)
	s.TimerInterval = a.num(idTimerInterval, s.TimerInterval)
	s.Tolerance = a.num(idTol, s.Tolerance)
	s.RearmDelay = a.num(idRearmMs, s.RearmDelay)
	s.PollMs = a.num(idPoll, s.PollMs)
	s.AutoRearm = a.checked(idAutoRearm)
	s.RestoreMouse = a.checked(idRestore)
	s.ClickMethod = ClickHardware
	if a.checked(idClickMethod) {
		s.ClickMethod = ClickNoActivate
	}
	s.ShowMarkers = a.checked(idMarkers)
	s.TopMost = a.checked(idTopmost)
	a.set = s.sanitized()
	a.eng.SetSettings(a.set)
	a.updateModeEnables()
}

// showSanitized puts clamped values back into the boxes (e.g. 0 seconds -> 1).
func (a *app) showSanitized() {
	for id, v := range map[int]int{
		idBurstSecs: a.set.BurstSeconds, idBurstInterval: a.set.BurstInterval,
		idTimerInterval: a.set.TimerInterval,
		idTol:           a.set.Tolerance, idRearmMs: a.set.RearmDelay, idPoll: a.set.PollMs,
	} {
		if a.num(id, -1) != v {
			setWindowText(a.h[id], strconv.Itoa(v))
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

func (a *app) registerHotkeys() {
	for _, k := range []struct {
		id   int
		vk   uint32
		name string
	}{{hkToggle, vkF6, "F6"}, {hkAdd, vkF7, "F7"}, {hkClickPt, vkF8, "F8"}} {
		if !registerHotKey(a.hwnd, k.id, modNoRepeat, k.vk) {
			a.hotkeyErr = append(a.hotkeyErr, k.name)
		}
	}
}

func (a *app) save() {
	c := config{Settings: a.set}
	a.eng.mu.Lock()
	for _, s := range a.eng.spots {
		c.Spots = append(c.Spots, spotConfig{s.Watch.X, s.Watch.Y, s.Click.X, s.Click.Y, s.Same})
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

func (a *app) addSpot(pt POINT) {
	e := a.eng
	e.mu.Lock()
	if len(e.spots) >= maxSpots {
		e.mu.Unlock()
		messageBox(a.hwnd, fmt.Sprintf("You can watch up to %d spots.", maxSpots), "Spot Clicker", mbOK|mbIconWarning)
		return
	}
	s := &Spot{Watch: pt, Click: pt, Same: true}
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

func (a *app) removeSelected() {
	e := a.eng
	e.mu.Lock()
	if a.selected >= 0 && a.selected < len(e.spots) {
		e.spots = append(e.spots[:a.selected], e.spots[a.selected+1:]...)
		if a.selected >= len(e.spots) {
			a.selected = len(e.spots) - 1
		}
	}
	e.mu.Unlock()
	a.spotsChanged()
}

func (a *app) clearSpots() {
	a.eng.mu.Lock()
	a.eng.spots = nil
	a.eng.mu.Unlock()
	a.selected = -1
	a.spotsChanged()
}

func (a *app) spotsChanged() {
	n := a.spotCount()
	if a.selected >= n {
		a.selected = n - 1
	}
	if a.selected >= 0 {
		if a.selected < a.scroll {
			a.scroll = a.selected
		} else if a.selected >= a.scroll+listRows {
			a.scroll = a.selected - listRows + 1
		}
	}
	a.scroll = max(0, min(a.scroll, n-listRows))
	a.tick()
	a.rebuildMarkers()
	a.save()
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
			messageBox(a.hwnd, "Add at least one spot first.\n\nClick \"Add spot\", or point the mouse at the spot and press F7.", "Spot Clicker", mbOK|mbIconWarning)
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
		v := spotView{Watch: s.Watch, Click: s.clickPoint(), Same: s.Same, Now: s.now, HasNow: s.hasNow, Clicks: s.clicks}
		switch s.state {
		case StStopped:
			v.Label, v.Color = "Stopped", colGray
		case StArming:
			v.Label, v.Color = "Getting ready", colAmber
			if s.clicks > 0 {
				v.Label = "Re-arming"
			}
		case StWatching:
			v.Label, v.Color = "Watching", colGreen
			v.Base, v.HasBase = s.base, true
		case StBursting:
			left := int(math.Ceil(s.until.Sub(now).Seconds()))
			v.Label, v.Color = fmt.Sprintf("Clicking %ds", max(left, 0)), colRed
			v.Base, v.HasBase = s.base, true
		case StDone:
			v.Label, v.Color = "Done", colBlue
			v.Base, v.HasBase = s.base, true
		case StTicking:
			v.Label, v.Color = "Clicking", colRed
		}
		if s.state != StBursting && s.state != StTicking && !s.lastClick.IsZero() && now.Sub(s.lastClick) < 700*time.Millisecond {
			v.Label, v.Color = "Clicked!", colRed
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

func (a *app) coveredSpot(views []spotView) int {
	if isIconic(a.hwnd) || a.pick != nil {
		return -1
	}
	r := getWindowRect(a.hwnd)
	for i, v := range views {
		if v.Watch.X >= r.Left && v.Watch.X < r.Right && v.Watch.Y >= r.Top && v.Watch.Y < r.Bottom {
			return i
		}
	}
	return -1
}

func (a *app) updateStatus(views []spotView, st Stats, running bool, msg string) {
	var status, stats string
	warn := false
	n := len(views)
	plural := func(k int, word string) string {
		if k == 1 {
			return fmt.Sprintf("%d %s", k, word)
		}
		return fmt.Sprintf("%d %ss", k, word)
	}
	switch {
	case a.coveredSpot(views) >= 0:
		status = fmt.Sprintf("Spot %d is underneath this window. Move this window so it doesn't cover your spots.", a.coveredSpot(views)+1)
		warn = true
	case running && a.set.Mode == ModeTimer:
		status = fmt.Sprintf("Auto-clicking %s.  %s so far.", plural(n, "spot"), plural(st.TotalClicks, "click"))
	case running:
		status = fmt.Sprintf("Watching %s.  %s so far.", plural(n, "spot"), plural(st.TotalClicks, "click"))
	case msg != "":
		status, warn = msg, true
	case n == 0:
		status = "Add a spot to watch: click \"Add spot\", or point the mouse at it and press F7."
	default:
		status = fmt.Sprintf("Ready with %s. Press F6 or \"Start watching\".", plural(n, "spot"))
	}
	if running && a.set.Mode == ModeTimer {
		method := "move mouse"
		if a.set.ClickMethod == ClickNoActivate {
			method = "non-activating"
		}
		stats = fmt.Sprintf("Clicking every %d ms   |   method: %s", a.set.TimerInterval, method)
	} else if running {
		if now := time.Now(); now.Sub(a.rateAt) >= time.Second {
			a.rate = float64(st.Scans-a.rateScans) / now.Sub(a.rateAt).Seconds()
			a.rateAt, a.rateScans = now, st.Scans
		}
		stats = fmt.Sprintf("Screen check: %.2f ms for all spots   |   %.0f checks per second", float64(st.ScanAvg.Microseconds())/1000, a.rate)
		if st.LastReact > 0 {
			stats += fmt.Sprintf("   |   Last reaction: %.2f ms", float64(st.LastReact.Microseconds())/1000)
		}
	}
	hint := "Hotkeys:  F6 start / stop    F7 add a spot at the mouse    F8 set the selected spot's click point at the mouse\r\n" +
		"Emergency stop: push the mouse into the top-left corner of your main screen."
	if len(a.hotkeyErr) > 0 {
		hint += "\r\nNot available (used by another program): " + strings.Join(a.hotkeyErr, ", ")
	}
	if warn != a.statusWarn {
		a.statusWarn = warn
		invalidate(a.lblStatus)
	}
	setTextIfChanged(a.lblStatus, status)
	setTextIfChanged(a.lblStats, stats)
	setTextIfChanged(a.hint, hint)
}

func setTextIfChanged(hwnd uintptr, s string) {
	if getWindowText(hwnd) != s {
		setWindowText(hwnd, s)
	}
}

// ---- window procedures ----

func wndProc(hwnd, msg, wp, lp uintptr) uintptr {
	a := theApp
	switch uint32(msg) {
	case wmCommand:
		a.onCommand(int(loword(wp)), hiword(wp))
		return 0
	case wmDrawItem:
		if a.drawStartButton((*DRAWITEMSTRUCT)(unsafe.Pointer(lp))) {
			return 1
		}
	case wmCtlColorStatic, wmCtlColorBtn:
		hdc := wp
		setBkColor(hdc, colBg)
		switch {
		case lp == a.hint || lp == a.lblStats:
			setTextColor(hdc, colMuted)
		case lp == a.lblStatus && a.statusWarn:
			setTextColor(hdc, colRed)
		default:
			setTextColor(hdc, colText)
		}
		return a.bgBrush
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
		a.dpi = int(loword(wp))
		a.createFonts()
		a.layout()
		r := (*RECT)(unsafe.Pointer(lp))
		setWindowPos(hwnd, 0, r.Left, r.Top, r.Right-r.Left, r.Bottom-r.Top, swpNoZOrder|swpNoActivate)
		a.resizeWindow()
		a.rebuildMarkers()
		return 0
	case wmClose:
		a.eng.Stop("")
		a.save()
		destroyWindow(hwnd)
		return 0
	case wmDestroy:
		for _, id := range []int{hkToggle, hkAdd, hkClickPt} {
			unregisterHotKey(hwnd, id)
		}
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
	switch id {
	case idBurstSecs, idBurstInterval, idTimerInterval, idTol, idRearmMs, idPoll:
		if code == enChange {
			a.readSettings()
		}
		return
	}
	if code != bnClicked {
		return
	}
	switch id {
	case idAdd:
		a.startPick(pickAddSpot, -1)
	case idSetClick:
		if i := a.targetSpot(); i >= 0 {
			a.startPick(pickClickPoint, i)
		} else {
			messageBox(a.hwnd, "Select a spot in the list first.", "Spot Clicker", mbOK)
		}
	case idRemove:
		a.removeSelected()
	case idClear:
		if a.spotCount() > 0 && messageBox(a.hwnd, "Remove all spots?", "Spot Clicker", mbYesNo|mbIconWarning) == idYes {
			a.clearSpots()
		}
	case idModeOnce, idModeBurst, idModeTimer:
		setCheck(a.h[idModeOnce], id == idModeOnce)
		setCheck(a.h[idModeBurst], id == idModeBurst)
		setCheck(a.h[idModeTimer], id == idModeTimer)
		a.readSettings()
	case idAutoRearm, idRestore, idClickMethod:
		a.readSettings()
	case idMarkers:
		a.readSettings()
		a.rebuildMarkers()
	case idTopmost:
		a.readSettings()
		a.applyTopmost()
	case idStart:
		a.toggle()
	}
}

func (a *app) onHotkey(id int) {
	switch id {
	case hkEsc:
		a.finishPick(false, POINT{}, false)
	case hkToggle:
		if a.pick != nil {
			a.finishPick(false, POINT{}, false)
			return
		}
		a.toggle()
	case hkAdd:
		if a.pick == nil {
			a.addSpot(getCursorPos())
		}
	case hkClickPt:
		if a.pick != nil {
			return
		}
		if i := a.targetSpot(); i >= 0 {
			a.setClickPoint(i, getCursorPos(), false)
		}
	}
}

func (a *app) drawStartButton(d *DRAWITEMSTRUCT) bool {
	if d.CtlID != idStart {
		return false
	}
	pressed := d.ItemState&odsSelected != 0
	start := "Start watching   (F6)"
	if a.set.Mode == ModeTimer {
		start = "Start clicking   (F6)"
	}
	col, text := colGreen, start
	if a.running {
		col, text = colRed, "Stop   (F6)"
	}
	if pressed {
		col = darken(col)
	}
	fillRect(d.HDC, d.RcItem, colBg)
	roundRect(d.HDC, d.RcItem, a.sc(10), col, col)
	setBkMode(d.HDC, bkTransparent)
	setTextColor(d.HDC, rgb(255, 255, 255))
	selectObject(d.HDC, a.fontBig)
	drawText(d.HDC, text, d.RcItem, dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)
	return true
}

func darken(c uint32) uint32 {
	r, g, b := c&0xFF, (c>>8)&0xFF, (c>>16)&0xFF
	return rgb(uint8(r*4/5), uint8(g*4/5), uint8(b*4/5))
}

// ---- spot list ----

type column struct {
	x, w  int32
	title string
	align uint32
}

var listCols = []column{
	{8, 24, "#", dtLeft},
	{34, 88, "Watch at", dtLeft},
	{124, 88, "Click at", dtLeft},
	{214, 86, "Start color", dtLeft},
	{302, 86, "Color now", dtLeft},
	{390, 92, "Status", dtLeft},
	{482, 42, "Clicks", dtRight},
}

func listProc(hwnd, msg, wp, lp uintptr) uintptr {
	a := theApp
	switch uint32(msg) {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		a.paintList(hwnd)
		return 0
	case 0x0087: // WM_GETDLGCODE: we handle the arrow keys ourselves
		return 0x1
	case wmLButtonDown:
		setFocus(hwnd)
		y := int32(int16(hiword(lp)))
		if y >= a.sc(listHeadH) {
			row := int((y-a.sc(listHeadH))/a.sc(listRowH)) + a.scroll
			if row < len(a.view) {
				a.selected = row
				invalidate(hwnd)
			}
		}
		return 0
	case wmMouseWheel:
		delta := int(int16(hiword(wp)))
		a.scroll = max(0, min(a.scroll-delta/120, len(a.view)-listRows))
		invalidate(hwnd)
		return 0
	case wmKeyDown:
		switch wp {
		case vkDelete:
			a.removeSelected()
		case 0x26: // up
			if a.selected > 0 {
				a.selected--
				a.spotsChangedLight()
			}
		case 0x28: // down
			if a.selected < len(a.view)-1 {
				a.selected++
				a.spotsChangedLight()
			}
		}
		return 0
	}
	return defWindowProc(hwnd, msg, wp, lp)
}

// spotsChangedLight keeps the selection visible without saving.
func (a *app) spotsChangedLight() {
	if a.selected < a.scroll {
		a.scroll = a.selected
	} else if a.selected >= a.scroll+listRows {
		a.scroll = a.selected - listRows + 1
	}
	invalidate(a.list)
}

func (a *app) paintList(hwnd uintptr) {
	var ps PAINTSTRUCT
	hdc := beginPaint(hwnd, &ps)
	defer endPaint(hwnd, &ps)
	rc := getClientRect(hwnd)
	mdc := createCompatibleDC(hdc)
	bmp := createCompatibleBitmap(hdc, rc.Right, rc.Bottom)
	oldBmp := selectObject(mdc, bmp)
	defer func() {
		bitBlt(hdc, 0, 0, rc.Right, rc.Bottom, mdc, 0, 0)
		selectObject(mdc, oldBmp)
		deleteObject(bmp)
		deleteDC(mdc)
	}()

	fillRect(mdc, rc, colBg)
	headH, rowH := a.sc(listHeadH), a.sc(listRowH)
	fillRect(mdc, RECT{0, 0, rc.Right, headH}, colHead)
	fillRect(mdc, RECT{0, headH - 1, rc.Right, headH}, colBorder)
	setBkMode(mdc, bkTransparent)
	oldFont := selectObject(mdc, a.fontSmallB)
	defer selectObject(mdc, oldFont)
	setTextColor(mdc, colMuted)
	cell := func(c column, top, bottom int32) RECT {
		return RECT{a.sc(c.x), top, a.sc(c.x + c.w), bottom}
	}
	for _, c := range listCols {
		drawText(mdc, c.title, cell(c, 0, headH), c.align|dtVCenter|dtSingleLine|dtNoPrefix)
	}

	selectObject(mdc, a.fontN)
	if len(a.view) == 0 {
		setTextColor(mdc, colMuted)
		body := RECT{a.sc(16), headH + a.sc(40), rc.Right - a.sc(16), rc.Bottom}
		drawText(mdc, "No spots yet.\r\nClick \"Add spot\", or point the mouse at a spot and press F7.", body, dtCenter|dtWordBreak|dtNoPrefix)
	}
	for i := a.scroll; i < len(a.view) && i < a.scroll+listRows; i++ {
		v := a.view[i]
		top := headH + int32(i-a.scroll)*rowH
		bottom := top + rowH
		if i == a.selected {
			fillRect(mdc, RECT{0, top, rc.Right, bottom}, colSel)
		}
		fillRect(mdc, RECT{0, bottom - 1, rc.Right, bottom}, colBorder)
		flags := uint32(dtVCenter | dtSingleLine | dtNoPrefix | dtEndEllipsis)
		text := func(col int, s string, color uint32) {
			setTextColor(mdc, color)
			drawText(mdc, s, cell(listCols[col], top, bottom), listCols[col].align|flags)
		}
		swatch := func(col int, c RGB) {
			x := a.sc(listCols[col].x)
			sz := a.sc(14)
			y := top + (rowH-sz)/2
			fillRect(mdc, RECT{x, y, x + sz, y + sz}, c.colorref())
			frameRect(mdc, RECT{x, y, x + sz, y + sz}, rgb(156, 163, 175))
			setTextColor(mdc, colText)
			drawText(mdc, c.hex(), RECT{x + sz + a.sc(6), top, a.sc(listCols[col].x + listCols[col].w), bottom}, flags)
		}
		text(0, strconv.Itoa(i+1), colText)
		text(1, fmt.Sprintf("%d, %d", v.Watch.X, v.Watch.Y), colText)
		if v.Same {
			text(2, "same spot", colMuted)
		} else {
			text(2, fmt.Sprintf("%d, %d", v.Click.X, v.Click.Y), colText)
		}
		if v.HasBase {
			swatch(3, v.Base)
		} else {
			text(3, "-", colMuted)
		}
		if v.HasNow {
			swatch(4, v.Now)
		}
		dot := a.sc(8)
		dx, dy := a.sc(listCols[5].x), top+(rowH-dot)/2
		roundRect(mdc, RECT{dx, dy, dx + dot, dy + dot}, dot, v.Color, v.Color)
		setTextColor(mdc, v.Color)
		drawText(mdc, v.Label, RECT{dx + dot + a.sc(6), top, a.sc(listCols[5].x + listCols[5].w), bottom}, flags)
		text(6, strconv.Itoa(v.Clicks), colText)
	}
	if n := len(a.view); n > listRows {
		setTextColor(mdc, colMuted)
		selectObject(mdc, a.fontSmall)
		more := fmt.Sprintf("%d-%d of %d (scroll)", a.scroll+1, min(a.scroll+listRows, n), n)
		drawText(mdc, more, RECT{0, rc.Bottom - a.sc(16), rc.Right - a.sc(8), rc.Bottom}, dtRight|dtSingleLine|dtNoPrefix)
	}
	frameRect(mdc, rc, colBorder)
}
