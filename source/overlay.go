//go:build windows

package main

import (
	"fmt"
	"strconv"
	"syscall"
	"unsafe"
)

const (
	pickAddSpot    = 1
	pickClickPoint = 2

	pickLeft  = 1
	pickRight = 2

	zoomCells = 17 // pixels across the magnifier; odd so there is a centre pixel
	zoomCell  = 10 // size of one magnified pixel at 96 DPI
)

// picker is active while the user chooses a point on screen. A low-level
// mouse hook catches (and swallows) the next click wherever it lands, so it
// works no matter which window has focus. A magnifier follows the cursor.
type picker struct {
	mode   int
	spot   int
	text   string
	banner uintptr
	zoom   uintptr
	hook   uintptr
	down   bool
	downPt POINT
	cur    POINT
	color  RGB
}

var mouseHookCallback = syscall.NewCallback(mouseHook)

func (a *app) startPick(mode, spot int) {
	if a.pick != nil {
		return
	}
	p := &picker{mode: mode, spot: spot}
	cancel := a.keys["cancelPick"]
	if mode == pickAddSpot {
		p.text = "Click the spot to watch      Right-click = cancel"
	} else {
		p.text = fmt.Sprintf("Click where %s should click      Right-click = click the watched spot itself", a.titleAt(spot))
	}
	if cancel.Key != 0 {
		p.text += "      " + cancel.String() + " = cancel"
	}
	p.hook = setMouseHook(mouseHookCallback, a.hinst)
	if p.hook == 0 {
		msg := "Couldn't start picking."
		if k := a.keyFor("addAtMouse"); k != "" {
			msg += " Point the mouse at the spot and press " + k + " instead."
		}
		messageBox(a.hwnd, msg, "Spot Clicker", mbOK|mbIconWarning)
		return
	}
	a.pick = p
	if cancel.Key != 0 {
		registerHotKey(a.hwnd, hotkeyID("cancelPick"), cancel.Mods, cancel.Key)
	}

	const exStyle = wsExTopmost | wsExLayered | wsExTransparent | wsExToolWindow | wsExNoActivate
	wa := monitorWorkArea(getCursorPos())
	bw := min(a.sc(820), wa.Right-wa.Left-a.sc(40))
	bx := wa.Left + (wa.Right-wa.Left-bw)/2
	p.banner = createWindow(exStyle, bannerClass, "", wsPopup, bx, wa.Top+a.sc(24), bw, a.sc(44), 0, 0, a.hinst)
	setLayeredAlpha(p.banner, 240)
	excludeFromCapture(p.banner)
	showWindow(p.banner, swShowNA)

	p.zoom = createWindow(exStyle, zoomClass, "", wsPopup, 0, 0, 1, 1, 0, 0, a.hinst)
	setLayeredAlpha(p.zoom, 255)
	excludeFromCapture(p.zoom)
	a.updateZoom()
	showWindow(p.zoom, swShowNA)
	setTimer(a.hwnd, timerZoom, 15)

	// Hide ourselves last: the hook is already catching clicks by now.
	showWindow(a.hwnd, swHide)
}

func (a *app) finishPick(ok bool, pt POINT, sameAsWatch bool) {
	p := a.pick
	if p == nil {
		return
	}
	a.pick = nil
	unhook(p.hook)
	killTimer(a.hwnd, timerZoom)
	unregisterHotKey(a.hwnd, hotkeyID("cancelPick"))
	destroyWindow(p.banner)
	destroyWindow(p.zoom)
	showWindow(a.hwnd, swShow)
	setForegroundWindow(a.hwnd)
	if !ok {
		return
	}
	switch p.mode {
	case pickAddSpot:
		a.addSpot(pt)
	case pickClickPoint:
		a.setClickPoint(p.spot, pt, sameAsWatch)
	}
}

// onPickClick runs on the UI thread after the hook reports a click.
func (a *app) onPickClick(button uintptr) {
	p := a.pick
	if p == nil {
		return
	}
	if button == pickLeft {
		a.finishPick(true, p.downPt, false)
	} else {
		a.finishPick(p.mode == pickClickPoint, getCursorPos(), true)
	}
}

func mouseHook(code, wp, lp uintptr) uintptr {
	a := theApp
	if int32(code) >= 0 && a.pick != nil {
		info := (*MSLLHOOKSTRUCT)(unsafe.Pointer(lp))
		// Let our own (injected) clicks through: the engine may be running.
		if info.Flags&llmhfInjected == 0 {
			switch uint32(wp) {
			case wmLButtonDown:
				a.pick.down, a.pick.downPt = true, info.Pt
				return 1
			case wmLButtonUp:
				if a.pick.down {
					postMessage(a.hwnd, wmPickDone, pickLeft, 0)
				}
				return 1
			case wmRButtonDown:
				return 1
			case wmRButtonUp:
				postMessage(a.hwnd, wmPickDone, pickRight, 0)
				return 1
			}
		}
	}
	return callNextHook(code, wp, lp)
}

func (a *app) zoomSize() (w, h int32) {
	w = zoomCells * a.sc(zoomCell)
	return w, w + a.sc(30)
}

// updateZoom moves the magnifier next to the cursor and redraws it.
func (a *app) updateZoom() {
	p := a.pick
	if p == nil {
		return
	}
	p.cur = getCursorPos()
	p.color = a.preview.at(p.cur.X, p.cur.Y)
	w, h := a.zoomSize()
	gap := a.sc(24)
	wa := monitorWorkArea(p.cur)
	x, y := p.cur.X+gap, p.cur.Y+gap
	if x+w > wa.Right {
		x = p.cur.X - gap - w
	}
	if y+h > wa.Bottom {
		y = p.cur.Y - gap - h
	}
	setWindowPos(p.zoom, hwndTopmost, x, y, w, h, swpNoActivate)
	invalidate(p.zoom)
}

func zoomProc(hwnd, msg, wp, lp uintptr) uintptr {
	a := theApp
	switch uint32(msg) {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		var ps PAINTSTRUCT
		hdc := beginPaint(hwnd, &ps)
		if p := a.pick; p != nil {
			a.paintZoom(hdc, getClientRect(hwnd), p)
		}
		endPaint(hwnd, &ps)
		return 0
	}
	return defWindowProc(hwnd, msg, wp, lp)
}

func (a *app) paintZoom(hdc uintptr, rc RECT, p *picker) {
	mdc := createCompatibleDC(hdc)
	bmp := createCompatibleBitmap(hdc, rc.Right, rc.Bottom)
	old := selectObject(mdc, bmp)

	cell := a.sc(zoomCell)
	size := zoomCells * cell
	half := int32(zoomCells / 2)
	stretchBlt(mdc, 0, 0, size, size, a.preview.screen, p.cur.X-half, p.cur.Y-half, zoomCells, zoomCells)
	// Outline the 3x3 block the clicker averages, in black and white so it
	// shows on any background.
	box := RECT{(half - 1) * cell, (half - 1) * cell, (half + 2) * cell, (half + 2) * cell}
	frameRect(mdc, box, rgb(0, 0, 0))
	frameRect(mdc, RECT{box.Left - 1, box.Top - 1, box.Right + 1, box.Bottom + 1}, rgb(255, 255, 255))

	bar := RECT{0, size, rc.Right, rc.Bottom}
	fillRect(mdc, bar, rgb(17, 24, 39))
	sw := a.sc(12)
	sx, sy := a.sc(8), size+(bar.Bottom-size-sw)/2
	fillRect(mdc, RECT{sx, sy, sx + sw, sy + sw}, p.color.colorref())
	frameRect(mdc, RECT{sx, sy, sx + sw, sy + sw}, rgb(255, 255, 255))
	setBkMode(mdc, bkTransparent)
	setTextColor(mdc, rgb(255, 255, 255))
	oldFont := selectObject(mdc, a.fontSmallB)
	label := fmt.Sprintf("%d, %d   %s", p.cur.X, p.cur.Y, p.color.hex())
	drawText(mdc, label, RECT{sx + sw + a.sc(6), size, rc.Right - a.sc(4), rc.Bottom}, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
	frameRect(mdc, rc, rgb(17, 24, 39))

	bitBlt(hdc, 0, 0, rc.Right, rc.Bottom, mdc, 0, 0)
	selectObject(mdc, oldFont)
	selectObject(mdc, old)
	deleteObject(bmp)
	deleteDC(mdc)
}

func bannerProc(hwnd, msg, wp, lp uintptr) uintptr {
	a := theApp
	if uint32(msg) == wmPaint {
		var ps PAINTSTRUCT
		hdc := beginPaint(hwnd, &ps)
		rc := getClientRect(hwnd)
		fillRect(hdc, rc, rgb(17, 24, 39))
		setBkMode(hdc, bkTransparent)
		setTextColor(hdc, rgb(255, 255, 255))
		selectObject(hdc, a.fontB)
		if a.pick != nil {
			drawText(hdc, a.pick.text, rc, dtCenter|dtVCenter|dtSingleLine|dtNoPrefix|dtEndEllipsis)
		}
		endPaint(hwnd, &ps)
		return 0
	}
	return defWindowProc(hwnd, msg, wp, lp)
}

// marker is a small click-through shape drawn on top of the screen: a ring
// around a watched spot, or a cross on a separate click point. The centre
// is left open so the marker never covers the pixels being watched.
type marker struct {
	hwnd  uintptr
	spot  int
	cross bool
	color uint32
}

func (a *app) destroyMarkers() {
	for _, m := range a.markers {
		destroyWindow(m.hwnd)
	}
	a.markers = nil
	a.markerBy = map[uintptr]*marker{}
}

func (a *app) rebuildMarkers() {
	a.destroyMarkers()
	if !a.set.ShowMarkers {
		return
	}
	a.eng.mu.Lock()
	type want struct {
		pt    POINT
		spot  int
		cross bool
	}
	var ws []want
	for i, s := range a.eng.spots {
		ws = append(ws, want{s.Watch, i, false})
		if !s.Same {
			ws = append(ws, want{s.Click, i, true})
		}
	}
	a.eng.mu.Unlock()
	for _, w := range ws {
		a.createMarker(w.pt, w.spot, w.cross)
	}
	a.updateMarkers(a.view)
}

func (a *app) createMarker(pt POINT, spot int, cross bool) {
	size, c := a.sc(38), a.sc(14)
	hwnd := createWindow(wsExTopmost|wsExLayered|wsExTransparent|wsExToolWindow|wsExNoActivate,
		markerClass, "", wsPopup, pt.X-c, pt.Y-c, size, size, 0, 0, a.hinst)
	if hwnd == 0 {
		return
	}
	m := &marker{hwnd: hwnd, spot: spot, cross: cross, color: th.muted}
	a.markers = append(a.markers, m)
	a.markerBy[hwnd] = m

	outer, inner, gap, half := a.sc(11), a.sc(8), a.sc(4), a.sc(1)
	rgn := createRectRgn(0, 0, 0, 0)
	if cross {
		for _, r := range []RECT{
			{c - outer, c - half, c - gap, c + half + 1},
			{c + gap + 1, c - half, c + outer + 1, c + half + 1},
			{c - half, c - outer, c + half + 1, c - gap},
			{c - half, c + gap + 1, c + half + 1, c + outer + 1},
		} {
			part := createRectRgn(r.Left, r.Top, r.Right, r.Bottom)
			combineRgn(rgn, rgn, part, rgnOr)
			deleteObject(part)
		}
	} else {
		o := createEllipticRgn(c-outer, c-outer, c+outer+1, c+outer+1)
		i := createEllipticRgn(c-inner, c-inner, c+inner+1, c+inner+1)
		combineRgn(rgn, o, i, rgnDiff)
		deleteObject(o)
		deleteObject(i)
	}
	label := createRectRgn(a.sc(23), a.sc(23), size, size)
	combineRgn(rgn, rgn, label, rgnOr)
	deleteObject(label)
	setWindowRgn(hwnd, rgn) // the window now owns rgn

	setLayeredAlpha(hwnd, 235)
	excludeFromCapture(hwnd)
	showWindow(hwnd, swShowNA)
}

func (a *app) updateMarkers(views []spotView) {
	for _, m := range a.markers {
		col := th.muted
		if m.spot < len(views) {
			col = views[m.spot].Color
		}
		if m.color != col {
			m.color = col
			invalidate(m.hwnd)
		}
	}
}

func markerProc(hwnd, msg, wp, lp uintptr) uintptr {
	a := theApp
	switch uint32(msg) {
	case wmMouseActivate:
		return maNoActivate
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		var ps PAINTSTRUCT
		hdc := beginPaint(hwnd, &ps)
		if m := a.markerBy[hwnd]; m != nil {
			rc := getClientRect(hwnd)
			fillRect(hdc, rc, m.color)
			setBkMode(hdc, bkTransparent)
			setTextColor(hdc, rgb(255, 255, 255))
			selectObject(hdc, a.fontSmallB)
			drawText(hdc, strconv.Itoa(m.spot+1), RECT{a.sc(23), a.sc(23), rc.Right, rc.Bottom},
				dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)
		}
		endPaint(hwnd, &ps)
		return 0
	}
	return defWindowProc(hwnd, msg, wp, lp)
}
