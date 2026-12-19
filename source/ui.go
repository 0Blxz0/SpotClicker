//go:build windows

package main

// Drawing for the main window: the color themes, a small painter that mixes
// smooth GDI+ shapes with ClearType GDI text, our own drawn controls
// (buttons, switches, mode tabs), the spot list and the window itself.

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ---- themes ----

// palette is one color theme. Colors are COLORREFs made with rgb().
type palette struct {
	dark                                 bool
	bg, card, field, hover, raised, line uint32
	text, muted, faint                   uint32
	accent, accentHot, onAccent          uint32
	switchOff, knobOff                   uint32
	green, red, amber, blue              uint32
	stop, stopHot                        uint32
}

var (
	lightTheme = palette{
		bg: rgb(243, 243, 246), card: rgb(255, 255, 255), field: rgb(241, 241, 245), hover: rgb(233, 233, 239),
		raised: rgb(255, 255, 255), line: rgb(226, 226, 233),
		text: rgb(24, 24, 32), muted: rgb(100, 100, 114), faint: rgb(160, 160, 172),
		accent: rgb(88, 80, 236), accentHot: rgb(72, 64, 218), onAccent: rgb(255, 255, 255),
		switchOff: rgb(210, 210, 220), knobOff: rgb(255, 255, 255),
		green: rgb(22, 163, 74), red: rgb(220, 38, 38), amber: rgb(212, 116, 6), blue: rgb(37, 99, 235),
		stop: rgb(220, 38, 38), stopHot: rgb(196, 30, 30),
	}
	darkTheme = palette{
		dark: true,
		bg:   rgb(17, 17, 20), card: rgb(26, 26, 31), field: rgb(36, 36, 43), hover: rgb(44, 44, 53),
		raised: rgb(58, 58, 68), line: rgb(45, 45, 54),
		text: rgb(236, 236, 241), muted: rgb(156, 156, 170), faint: rgb(102, 102, 116),
		accent: rgb(110, 102, 245), accentHot: rgb(129, 122, 250), onAccent: rgb(255, 255, 255),
		switchOff: rgb(64, 64, 76), knobOff: rgb(196, 196, 206),
		green: rgb(61, 214, 140), red: rgb(255, 99, 105), amber: rgb(255, 178, 36), blue: rgb(112, 184, 255),
		stop: rgb(229, 72, 77), stopHot: rgb(242, 94, 99),
	}
	th = &lightTheme // the theme in use
)

// mix blends color a over b: t = 1 gives a, t = 0 gives b.
func mix(a, b uint32, t float64) uint32 {
	ch := func(shift uint) uint8 {
		x, y := float64((a>>shift)&0xFF), float64((b>>shift)&0xFF)
		return uint8(math.Round(x*t + y*(1-t)))
	}
	return rgb(ch(0), ch(8), ch(16))
}

func inset(rc RECT, dx, dy int32) RECT {
	return RECT{rc.Left + dx, rc.Top + dy, rc.Right - dx, rc.Bottom - dy}
}

func overlaps(a, b RECT) bool {
	return a.Left < b.Right && b.Left < a.Right && a.Top < b.Bottom && b.Top < a.Bottom
}

// r scales a 96-DPI layout rectangle to the window's DPI.
func (a *app) r(rc RECT) RECT {
	return RECT{a.sc(rc.Left), a.sc(rc.Top), a.sc(rc.Right), a.sc(rc.Bottom)}
}

// ---- painter ----

// painter draws into an off-screen bitmap. Shapes go through GDI+ so their
// edges are smooth; text goes through GDI so it gets ClearType. The two don't
// share a device context well, so the GDI+ graphics is dropped before text.
type painter struct {
	dc      uintptr
	g       uintptr
	oldFont uintptr
}

// buffered paints a window through a back buffer so redraws don't flicker.
func buffered(hdc uintptr, rc RECT, paint func(p *painter)) {
	mdc := createCompatibleDC(hdc)
	bmp := createCompatibleBitmap(hdc, max(rc.Right, 1), max(rc.Bottom, 1))
	oldBmp := selectObject(mdc, bmp)
	setBkMode(mdc, bkTransparent)
	p := &painter{dc: mdc}
	paint(p)
	p.done()
	bitBlt(hdc, 0, 0, rc.Right, rc.Bottom, mdc, 0, 0)
	selectObject(mdc, oldBmp)
	deleteObject(bmp)
	deleteDC(mdc)
}

func (p *painter) gfx() uintptr {
	if p.g == 0 && gdiplusOK {
		p.g = gdipGraphics(p.dc)
	}
	return p.g
}

func (p *painter) flush() {
	if p.g != 0 {
		pGdipDeleteGraphics.Call(p.g)
		p.g = 0
	}
}

func (p *painter) done() {
	p.flush()
	if p.oldFont != 0 {
		selectObject(p.dc, p.oldFont)
	}
}

func (p *painter) font(f uintptr) {
	p.flush()
	if old := selectObject(p.dc, f); p.oldFont == 0 {
		p.oldFont = old
	}
}

// fill paints a plain rectangle.
func (p *painter) fill(rc RECT, c uint32) {
	if p.g == 0 {
		fillRect(p.dc, rc, c)
		return
	}
	p.round(rc, 0, c)
}

// round paints a rectangle with corners of radius r.
func (p *painter) round(rc RECT, r int32, c uint32) {
	w, h := rc.Right-rc.Left, rc.Bottom-rc.Top
	if w <= 0 || h <= 0 {
		return
	}
	g := p.gfx()
	if g == 0 { // no GDI+: plain GDI, with rougher corners
		if r <= 0 {
			fillRect(p.dc, rc, c)
		} else {
			roundRect(p.dc, rc, 2*r, c, c)
		}
		return
	}
	br := gdipBrush(c)
	defer pGdipDeleteBrush.Call(br)
	x, y, fw, fh := float32(rc.Left), float32(rc.Top), float32(w), float32(h)
	rad := min(float32(r), fw/2, fh/2)
	if rad <= 0 {
		pGdipFillRectangle.Call(g, br, f32(x), f32(y), f32(fw), f32(fh))
		return
	}
	path := gdipRoundPath(x, y, fw, fh, rad)
	pGdipFillPath.Call(g, br, path)
	pGdipDeletePath.Call(path)
}

// frame paints a rounded rectangle with a 1px border.
func (p *painter) frame(rc RECT, r int32, fill, border uint32) {
	p.round(rc, r, border)
	p.round(inset(rc, 1, 1), r-1, fill)
}

// outline strokes a rounded rectangle just inside rc.
func (p *painter) outline(rc RECT, r int32, c uint32, width int32) {
	g := p.gfx()
	if g == 0 {
		frameRect(p.dc, rc, c)
		return
	}
	pen := gdipPen(c, float32(width))
	defer pGdipDeletePen.Call(pen)
	half := float32(width) / 2
	x, y := float32(rc.Left)+half, float32(rc.Top)+half
	w, h := float32(rc.Right-rc.Left-width), float32(rc.Bottom-rc.Top-width)
	rad := max(min(float32(r)-half, w/2, h/2), 0.5)
	path := gdipRoundPath(x, y, w, h, rad)
	pGdipDrawPath.Call(g, pen, path)
	pGdipDeletePath.Call(path)
}

// dot paints a circle of diameter d with its top-left corner at x, y.
func (p *painter) dot(x, y, d int32, c uint32) {
	g := p.gfx()
	if g == 0 {
		roundRect(p.dc, RECT{x, y, x + d, y + d}, d, c, c)
		return
	}
	br := gdipBrush(c)
	pGdipFillEllipse.Call(g, br, f32(float32(x)), f32(float32(y)), f32(float32(d)), f32(float32(d)))
	pGdipDeleteBrush.Call(br)
}

func (p *painter) text(s string, rc RECT, font uintptr, c uint32, flags uint32) {
	p.font(font)
	setTextColor(p.dc, c)
	drawText(p.dc, s, rc, flags|dtNoPrefix)
}

func (p *painter) measure(s string, font uintptr) int32 {
	p.font(font)
	w, _ := textExtent(p.dc, s)
	return w
}

func (p *painter) icon(icon uintptr, x, y, size int32) {
	if icon == 0 {
		return
	}
	p.flush()
	drawIcon(p.dc, x, y, icon, size)
}

// caps draws a small upper-case label with a little letter spacing and
// returns its width.
func (a *app) caps(p *painter, s string, rc RECT, c uint32, align uint32) int32 {
	s = strings.ToUpper(s)
	p.font(a.fontCaps)
	setTextCharacterExtra(p.dc, a.sc(1))
	w, _ := textExtent(p.dc, s)
	// DrawText aligns the text as if it had no extra spacing, so line it up here.
	switch {
	case align&dtRight != 0:
		rc.Left = rc.Right - w
	case align&dtCenter != 0:
		rc.Left += (rc.Right - rc.Left - w) / 2
	}
	setTextColor(p.dc, c)
	drawText(p.dc, s, rc, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix|dtNoClip)
	setTextCharacterExtra(p.dc, 0)
	return w
}

// label draws a setting's name, with its hint in smaller text underneath.
func (a *app) label(p *painter, label, hint string, rc RECT, active bool) {
	labelCol, hintCol := th.text, th.muted
	if !active {
		labelCol, hintCol = th.faint, th.faint
	}
	flags := uint32(dtLeft | dtSingleLine | dtEndEllipsis)
	if hint == "" {
		p.text(label, rc, a.fontN, labelCol, flags|dtVCenter)
		return
	}
	mid := (rc.Top + rc.Bottom) / 2
	p.text(label, RECT{rc.Left, rc.Top, rc.Right, mid + a.sc(1)}, a.fontN, labelCol, flags|dtBottom)
	p.text(hint, RECT{rc.Left, mid + a.sc(2), rc.Right, rc.Bottom}, a.fontSmall, hintCol, flags)
}

// drawSwitch draws an on/off switch filling rc.
func (a *app) drawSwitch(p *painter, rc RECT, on, hot, enabled bool) {
	h := rc.Bottom - rc.Top
	track, knob := th.switchOff, th.knobOff
	switch {
	case on && hot:
		track, knob = th.accentHot, th.onAccent
	case on:
		track, knob = th.accent, th.onAccent
	case hot:
		track = mix(th.switchOff, th.text, 0.85)
	}
	if !enabled {
		track = mix(track, th.card, 0.45)
	}
	p.round(rc, h/2, track)
	pad := max(2, h/6)
	d := h - 2*pad
	x := rc.Left + pad
	if on {
		x = rc.Right - pad - d
	}
	p.dot(x, rc.Top+pad, d, knob)
}

// pill draws a rounded status badge, a colored dot and label, starting at x
// and centered on cy. It returns the badge's width.
func (a *app) pill(p *painter, label string, c, base uint32, x, cy int32) int32 {
	h := a.sc(20)
	w := a.pillWidth(p, label)
	rc := RECT{x, cy - h/2, x + w, cy - h/2 + h}
	p.round(rc, h/2, mix(c, base, 0.14))
	d := a.sc(6)
	p.dot(rc.Left+a.sc(8), cy-d/2, d, c)
	p.text(label, RECT{rc.Left + a.sc(18), rc.Top, rc.Right, rc.Bottom}, a.fontSmallB, c, dtLeft|dtVCenter|dtSingleLine)
	return w
}

func (a *app) pillWidth(p *painter, label string) int32 {
	return p.measure(label, a.fontSmallB) + a.sc(26)
}

// ---- our own controls ----

const (
	wkStart     = iota // the big Start / Stop button
	wkAccent           // small filled button
	wkGhost            // small outlined button
	wkTheme            // the light / dark button in the header
	wkKeys             // the button in the header that opens the Hotkeys window
	wkKey              // a box in the Hotkeys window that records a hotkey
	wkTab              // one choice of the mode picker
	wkSwitch           // an on/off switch on its own
	wkSwitchRow        // a settings row: text on the left, switch on the right
)

// widget is one of our drawn controls. It acts like a push button: a click,
// or Space while it has the focus, runs its command.
type widget struct {
	hwnd      uintptr
	id        int
	kind      int
	text      string
	hint      string      // wkSwitchRow: smaller second line
	on        func() bool // wkTab: it's the chosen mode; switches: switched on
	hot, down bool
}

func widgetProc(hwnd, msg, wp, lp uintptr) uintptr {
	a := theApp
	w := a.widgets[hwnd]
	if w == nil {
		return defWindowProc(hwnd, msg, wp, lp)
	}
	if w.kind == wkKey {
		if r, ok := a.keyBoxMsg(w, uint32(msg), wp); ok {
			return r
		}
	}
	switch uint32(msg) {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		var ps PAINTSTRUCT
		hdc := beginPaint(hwnd, &ps)
		rc := getClientRect(hwnd)
		buffered(hdc, rc, func(p *painter) { a.paintWidget(p, w, rc) })
		endPaint(hwnd, &ps)
		return 0
	case wmMouseMove:
		if !w.hot {
			w.hot = true
			trackMouseLeave(hwnd)
			invalidate(hwnd)
		}
		return 0
	case wmMouseLeave:
		w.hot = false
		invalidate(hwnd)
		return 0
	case wmLButtonDown:
		setFocus(hwnd)
		w.down = true
		setCapture(hwnd)
		invalidate(hwnd)
		return 0
	case wmLButtonUp:
		if w.down {
			w.down = false
			releaseCapture()
			invalidate(hwnd)
			x, y := int32(int16(loword(lp))), int32(int16(hiword(lp)))
			if rc := getClientRect(hwnd); x >= 0 && y >= 0 && x < rc.Right && y < rc.Bottom {
				a.onCommand(w.id, bnClicked)
			}
		}
		return 0
	case wmCaptureChanged:
		if w.down {
			w.down = false
			invalidate(hwnd)
		}
		return 0
	case wmGetDlgCode: // take typed characters, so Space doesn't count as an unmatched shortcut and beep
		return dlgcWantChars
	case wmKeyDown:
		if wp == vkSpace {
			a.onCommand(w.id, bnClicked)
			return 0
		}
	case wmSetFocus, wmKillFocus, wmEnable:
		invalidate(hwnd)
	}
	return defWindowProc(hwnd, msg, wp, lp)
}

func (a *app) paintWidget(p *painter, w *widget, rc RECT) {
	enabled := isWindowEnabled(w.hwnd)
	on := w.on != nil && w.on()
	hot := (w.hot || w.down) && enabled
	center := uint32(dtCenter | dtVCenter | dtSingleLine)
	radius := a.sc(8)
	switch w.kind {
	case wkStart:
		radius = a.sc(12)
		p.fill(rc, th.bg)
		col, label := th.accent, "Start watching"
		if hot {
			col = th.accentHot
		}
		if !a.set.Mode.readsColor() {
			label = "Start clicking"
		}
		if a.running {
			col, label = th.stop, "Stop"
			if hot {
				col = th.stopHot
			}
		}
		p.round(rc, radius, col)
		p.text(label, rc, a.fontBig, th.onAccent, center)
		// A keycap at the right edge shows the hotkey.
		if key := a.keyFor("startStop"); key != "" {
			kw, kh := max(p.measure(key, a.fontSmallB)+a.sc(16), a.sc(30)), a.sc(22)
			top := (rc.Top + rc.Bottom - kh) / 2
			kc := RECT{rc.Right - a.sc(14) - kw, top, rc.Right - a.sc(14), top + kh}
			p.round(kc, a.sc(6), mix(th.onAccent, col, 0.2))
			p.text(key, kc, a.fontSmallB, th.onAccent, center)
		}
	case wkAccent:
		p.fill(rc, th.bg)
		col := th.accent
		switch {
		case !enabled:
			col = mix(th.accent, th.bg, 0.4)
		case hot:
			col = th.accentHot
		}
		p.round(rc, radius, col)
		p.text(w.text, rc, a.fontB, th.onAccent, center)
	case wkGhost, wkTheme, wkKeys:
		p.fill(rc, th.bg)
		fill, col := th.bg, th.text
		if hot {
			fill = th.hover
		}
		if !enabled {
			col = th.faint
		}
		p.frame(rc, radius, fill, th.line)
		switch w.kind {
		case wkTheme:
			a.paintThemeButton(p, rc, fill, col)
		case wkKeys:
			a.paintKeysButton(p, rc, col)
		default:
			p.text(w.text, rc, a.fontB, col, center)
		}
	case wkKey:
		radius = a.sc(7)
		a.paintKeyBox(p, w, rc, hot)
	case wkTab:
		radius = a.sc(7)
		p.fill(rc, th.field)
		col := th.muted
		if hot {
			col = th.text
		}
		if on {
			p.frame(rc, radius, th.raised, th.line)
			col = th.text
		}
		p.text(w.text, rc, a.fontB, col, center)
	case wkSwitch:
		radius = (rc.Bottom - rc.Top) / 2
		p.fill(rc, th.card)
		a.drawSwitch(p, rc, on, hot, enabled)
	case wkSwitchRow:
		p.fill(rc, th.card)
		pad := a.sc(10)
		if hot {
			p.round(inset(rc, 0, 1), radius, mix(th.hover, th.card, 0.6))
		} else {
			p.fill(RECT{rc.Left + pad, rc.Top, rc.Right - pad, rc.Top + 1}, th.line)
		}
		cy := (rc.Top + rc.Bottom) / 2
		sw := RECT{rc.Right - pad - a.sc(36), cy - a.sc(10), rc.Right - pad, cy + a.sc(10)}
		a.drawSwitch(p, sw, on, hot, enabled)
		a.label(p, w.text, w.hint, RECT{rc.Left + pad, rc.Top, sw.Left - a.sc(10), rc.Bottom}, enabled)
	}
	if a.kbCues && getFocus() == w.hwnd {
		p.outline(rc, radius, th.accent, a.sc(2))
	}
}

// paintKeysButton draws the header button that opens the Hotkeys window: a
// little keyboard and the word.
func (a *app) paintKeysButton(p *painter, rc RECT, col uint32) {
	w, h := a.sc(16), a.sc(12)
	x, y := rc.Left+a.sc(10), (rc.Top+rc.Bottom-h)/2
	p.outline(RECT{x, y, x + w, y + h}, a.sc(3), col, max(1, a.sc(1)))
	d := max(2, a.sc(2))
	for i := range int32(3) { // a row of keys
		p.dot(x+a.sc(3)+i*a.sc(4), y+a.sc(3), d, col)
	}
	p.round(RECT{x + a.sc(4), y + a.sc(7), x + w - a.sc(4), y + a.sc(7) + d}, d/2, col) // the space bar
	p.text("Hotkeys", RECT{x + w + a.sc(7), rc.Top, rc.Right - a.sc(6), rc.Bottom}, a.fontB, col, dtLeft|dtVCenter|dtSingleLine)
}

// paintThemeButton draws the header button that picks the color theme: an
// icon (half circle, sun or moon) and the theme's name.
func (a *app) paintThemeButton(p *painter, rc RECT, fill, col uint32) {
	d := a.sc(14)
	x, y := rc.Left+a.sc(11), (rc.Top+rc.Bottom-d)/2
	fx, fy, fd := float32(x), float32(y), float32(d)
	name := "Auto"
	switch a.set.Theme {
	case ThemeLight:
		name = "Light"
		if g := p.gfx(); g != 0 {
			pen := gdipPen(col, float32(a.sc(1))*1.5)
			cx, cy := fx+fd/2, fy+fd/2
			for i := range 8 {
				ang := float64(i) * math.Pi / 4
				c, s := float32(math.Cos(ang)), float32(math.Sin(ang))
				pGdipDrawLine.Call(g, pen, f32(cx+c*fd*0.36), f32(cy+s*fd*0.36), f32(cx+c*fd*0.5), f32(cy+s*fd*0.5))
			}
			pGdipDeletePen.Call(pen)
		}
		k := d * 2 / 5
		p.dot(x+(d-k)/2, y+(d-k)/2, k, col)
	case ThemeDark:
		name = "Dark"
		p.dot(x, y, d, col)
		k := d * 4 / 5
		p.dot(x+d/3, y-d/6, k, fill)
	default:
		if g := p.gfx(); g != 0 {
			pen := gdipPen(col, float32(a.sc(1))*1.5)
			pGdipDrawEllipse.Call(g, pen, f32(fx+1), f32(fy+1), f32(fd-2), f32(fd-2))
			pGdipDeletePen.Call(pen)
			br := gdipBrush(col)
			pGdipFillPie.Call(g, br, f32(fx+1), f32(fy+1), f32(fd-2), f32(fd-2), f32(90), f32(180))
			pGdipDeleteBrush.Call(br)
		}
	}
	p.text(name, RECT{x + d + a.sc(7), rc.Top, rc.Right - a.sc(6), rc.Bottom}, a.fontB, col, dtLeft|dtVCenter|dtSingleLine)
}

// ---- spot list ----

type column struct {
	x, w  int32
	title string
	align uint32
}

const (
	colOn = iota
	colNum
	colName
	colWatch
	colClick
	colColor
	colStatus
	colClicks
)

var listCols = [...]column{
	colOn:     {8, 32, "On", dtLeft},
	colNum:    {46, 18, "#", dtLeft},
	colName:   {66, 90, "Name", dtLeft},
	colWatch:  {162, 74, "Watch", dtLeft},
	colClick:  {238, 74, "Click", dtLeft},
	colColor:  {314, 76, "Color", dtLeft},
	colStatus: {394, 100, "Status", dtLeft},
	colClicks: {496, 46, "Clicks", dtRight},
}

// overListSwitch reports whether x (in list pixels) is on a row's switch.
func (a *app) overListSwitch(x int32) bool {
	c := listCols[colOn]
	return x >= a.sc(c.x-6) && x < a.sc(c.x+c.w+2)
}

func (a *app) paintList(p *painter, rc RECT) {
	p.fill(rc, th.card)
	headH, rowH := a.sc(listHeadH), a.sc(listRowH)
	for _, c := range listCols {
		a.caps(p, c.title, RECT{a.sc(c.x), 0, a.sc(c.x + c.w), headH}, th.faint, c.align)
	}
	p.fill(RECT{0, headH - 1, rc.Right, headH}, th.line)
	if len(a.view) == 0 {
		mid := headH + (rc.Bottom-headH)/2
		p.text("No spots yet", RECT{0, mid - a.sc(26), rc.Right, mid - a.sc(4)}, a.fontB, th.text, dtCenter|dtBottom|dtSingleLine)
		hint := a.addHint()
		p.text(strings.ToUpper(hint[:1])+hint[1:]+".", RECT{0, mid, rc.Right, mid + a.sc(20)},
			a.fontSmall, th.muted, dtCenter|dtSingleLine)
		return
	}
	focused := a.kbCues && getFocus() == a.list
	flags := uint32(dtVCenter | dtSingleLine | dtEndEllipsis)
	for i := a.scroll; i < len(a.view) && i < a.scroll+listRows; i++ {
		v := a.view[i]
		top := headH + int32(i-a.scroll)*rowH
		row := RECT{0, top + a.sc(2), rc.Right, top + rowH - a.sc(2)}
		switch {
		case i == a.selected:
			p.round(row, a.sc(8), mix(th.accent, th.card, 0.13))
			if focused {
				p.outline(row, a.sc(8), th.accent, a.sc(2))
			}
		case i == a.listHot:
			p.round(row, a.sc(8), mix(th.hover, th.card, 0.7))
		}
		cell := func(col int) RECT {
			c := listCols[col]
			return RECT{a.sc(c.x), top, a.sc(c.x + c.w), top + rowH}
		}
		textCol := th.text
		if !v.On {
			textCol = th.faint
		}

		sw := cell(colOn)
		swW, swH := a.sc(28), a.sc(16)
		swTop := top + (rowH-swH)/2
		a.drawSwitch(p, RECT{sw.Left, swTop, sw.Left + swW, swTop + swH}, v.On, i == a.listHot && a.listHotSwitch, true)

		p.text(strconv.Itoa(i+1), cell(colNum), a.fontSmallB, th.muted, flags)
		switch {
		case a.naming != nil && i == a.namingRow: // the name box sits in here
			p.frame(a.nameFrame(i), a.sc(6), th.field, th.accent)
		case v.Name == "":
			p.text(spotTitle("", i), cell(colName), a.fontN, th.faint, flags)
		default:
			p.text(v.Name, cell(colName), a.fontN, textCol, flags)
		}
		p.text(fmt.Sprintf("%d, %d", v.Watch.X, v.Watch.Y), cell(colWatch), a.fontN, textCol, flags)
		if v.Same {
			p.text("same spot", cell(colClick), a.fontN, th.faint, flags)
		} else {
			p.text(fmt.Sprintf("%d, %d", v.Click.X, v.Click.Y), cell(colClick), a.fontN, textCol, flags)
		}

		// While watching: starting color -> color now. Otherwise the color now.
		c := cell(colColor)
		sz := a.sc(14)
		y := top + (rowH-sz)/2
		swatch := func(x int32, col RGB) {
			cr := col.colorref()
			p.frame(RECT{x, y, x + sz, y + sz}, a.sc(4), cr, mix(th.text, cr, 0.22))
		}
		switch {
		case v.HasBase:
			swatch(c.Left, v.Base)
			arrowR := c.Left + sz + a.sc(16)
			p.text("→", RECT{c.Left + sz, top, arrowR, top + rowH}, a.fontSmall, th.faint, flags|dtCenter)
			if v.HasNow {
				swatch(arrowR, v.Now)
			}
		case v.HasNow:
			swatch(c.Left, v.Now)
			p.text(v.Now.hex(), RECT{c.Left + sz + a.sc(6), top, c.Right, top + rowH}, a.fontSmall, th.muted, flags)
		}

		a.pill(p, v.Label, v.Color, th.card, cell(colStatus).Left, top+rowH/2)
		p.text(strconv.Itoa(v.Clicks), cell(colClicks), a.fontN, textCol, flags|dtRight)
	}
	if n := len(a.view); n > listRows {
		track := RECT{rc.Right - a.sc(4), headH + a.sc(4), rc.Right - a.sc(1), rc.Bottom - a.sc(4)}
		h := track.Bottom - track.Top
		top := track.Top + h*int32(a.scroll)/int32(n)
		bottom := track.Top + h*int32(a.scroll+listRows)/int32(n)
		p.round(RECT{track.Left, top, track.Right, bottom}, a.sc(2), th.faint)
	}
}

// ---- the main window ----

// Layout, in 96-DPI pixels. The spots are on the left; the settings on the right.
var (
	rcIcon      = RECT{20, 17, 52, 49}
	rcTitle     = RECT{64, 13, 480, 36}
	rcSubtitle  = RECT{64, 36, 600, 53}
	rcPill      = RECT{536, 22, 752, 46} // right-aligned, as wide as its text
	rcKeysBtn   = RECT{760, 20, 848, 48}
	rcTheme     = RECT{856, 20, 936, 48}
	rcSpotsHead = RECT{20, 65, 116, 93}
	rcModeHead  = RECT{604, 65, 936, 93}
	rcSpotsCard = RECT{20, 100, 584, 458}
	rcList      = RECT{28, 104, 576, 454}
	rcStatus    = RECT{20, 468, 584, 488}
	rcStats     = RECT{20, 488, 584, 506}
	rcStart     = RECT{20, 516, 584, 568}
	rcModeCard  = RECT{604, 100, 936, 346}
	rcTabs      = RECT{616, 112, 924, 146}
	rcModeDesc  = RECT{618, 152, 922, 184}
	rcOptHead   = RECT{604, 352, 936, 380}
	rcOptCard   = RECT{604, 386, 936, 568}
	rcPollRow   = RECT{618, 390, 922, 428}
	rcFooter    = RECT{20, 584, 936, 624}
)

const (
	modeRowTop   = 188
	modeRowH     = 38
	optSwitchTop = 428
	optRowH      = 34
)

// modeRow is where row i of the mode card's settings goes.
func modeRow(i int) RECT {
	top := int32(modeRowTop + i*modeRowH)
	return RECT{618, top, 922, top + modeRowH}
}

// fieldParts lays out the right-hand side of a settings row: the number box
// and, if the row has one, the switch before it. The unit text goes after
// the box, in the last 24 pixels.
func fieldParts(f *field, row RECT) (box, sw RECT) {
	cy := (row.Top + row.Bottom) / 2
	right := row.Right - 24 - 8
	box = RECT{right - 68, cy - 14, right, cy + 14}
	if f.sw != 0 {
		sw = RECT{box.Left - 12 - 36, cy - 10, box.Left - 12, cy + 10}
	}
	return box, sw
}

func (a *app) paintMain(p *painter, rc, update RECT) {
	p.fill(rc, th.bg)
	show := func(r RECT) bool { return overlaps(a.r(r), update) }

	if show(RECT{0, 0, clientW, rcSpotsCard.Top}) {
		p.icon(a.logo, a.sc(rcIcon.Left), a.sc(rcIcon.Top), a.sc(rcIcon.Right-rcIcon.Left))
		p.text("Spot Clicker", a.r(rcTitle), a.fontTitle, th.text, dtLeft|dtVCenter|dtSingleLine)
		p.text("Clicks spots on your screen the moment they change color, or on a timer.", a.r(rcSubtitle),
			a.fontSmall, th.muted, dtLeft|dtVCenter|dtSingleLine)
		pr := a.r(rcPill)
		w := a.pillWidth(p, a.pillText)
		a.pill(p, a.pillText, a.pillColor, th.bg, pr.Right-w, (pr.Top+pr.Bottom)/2)

		hr := a.r(rcSpotsHead)
		w = a.caps(p, "Spots", hr, th.muted, dtLeft)
		count := fmt.Sprintf("%d / %d", len(a.view), maxSpots)
		p.text(count, RECT{hr.Left + w + a.sc(8), hr.Top, hr.Right, hr.Bottom}, a.fontSmall, th.faint, dtLeft|dtVCenter|dtSingleLine)
		a.caps(p, "Mode", a.r(rcModeHead), th.muted, dtLeft)
	}
	card := func(r RECT) { p.frame(a.r(r), a.sc(12), th.card, th.line) }
	if show(rcSpotsCard) {
		card(rcSpotsCard)
	}
	if show(rcModeCard) {
		card(rcModeCard)
		a.paintModeCard(p)
	}
	if show(rcOptHead) {
		a.caps(p, "Options", a.r(rcOptHead), th.muted, dtLeft)
	}
	if show(rcOptCard) {
		card(rcOptCard)
		a.paintField(p, fPoll, rcPollRow, a.set.Mode.readsColor())
	}
	if show(RECT{rcStatus.Left, rcStatus.Top, rcStats.Right, rcStats.Bottom}) {
		col := th.text
		if a.warn {
			col = th.red
		}
		p.text(a.status, a.r(rcStatus), a.fontN, col, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
		p.text(a.stats, a.r(rcStats), a.fontSmall, th.muted, dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis)
	}
	if show(rcFooter) {
		a.paintFooter(p)
	}
}

func (a *app) paintModeCard(p *painter) {
	p.round(a.r(rcTabs), a.sc(9), th.field)
	info := modeInfo[a.set.Mode]
	p.text(info.desc, a.r(rcModeDesc), a.fontSmall, th.muted, dtLeft|dtWordBreak)
	rows := modeFields[a.set.Mode]
	for i, f := range rows {
		row := modeRow(i)
		if i > 0 {
			rr := a.r(row)
			p.fill(RECT{rr.Left, rr.Top, rr.Right, rr.Top + 1}, th.line)
		}
		a.paintField(p, f, row, true)
	}
	if info.note != "" {
		top := modeRow(len(rows)).Top + 10
		p.text(info.note, a.r(RECT{618, top, 922, top + 34}), a.fontSmall, th.faint, dtLeft|dtWordBreak)
	}
}

// paintField draws a settings row: its label and hint, the frame around its
// number box (the edit control itself sits inside) and the unit after it.
func (a *app) paintField(p *painter, f *field, row96 RECT, active bool) {
	row := a.r(row96)
	box96, sw96 := fieldParts(f, row96)
	box := a.r(box96)
	right := box.Left
	if f.sw != 0 {
		right = a.r(sw96).Left
	}
	a.label(p, f.label, f.hint, RECT{row.Left, row.Top, right - a.sc(10), row.Bottom}, active)
	border := th.line
	if a.focusBox == f.box {
		border = th.accent
	}
	p.frame(box, a.sc(7), th.field, border)
	if f.unit != "" {
		col := th.muted
		if !active {
			col = th.faint
		}
		p.text(f.unit, RECT{box.Right + a.sc(8), row.Top, row.Right, row.Bottom}, a.fontN, col, dtLeft|dtVCenter|dtSingleLine)
	}
}

// footerKeys are the hotkeys the footer reminds you of, when they're set.
var footerKeys = []struct{ action, text string }{
	{"startStop", "Start / stop"},
	{"addAtMouse", "Add spot at mouse"},
	{"clickPointAtMouse", "Set click point at mouse"},
	{"cancelPick", "Cancel picking"},
}

func (a *app) paintFooter(p *painter) {
	r := a.r(rcFooter)
	p.fill(RECT{r.Left, r.Top, r.Right, r.Top + 1}, th.line)
	cy := (r.Top + r.Bottom) / 2
	kh := a.sc(20)
	x := r.Left
	for _, k := range footerKeys {
		key := a.keyFor(k.action)
		if key == "" {
			continue
		}
		kw := max(p.measure(key, a.fontSmallB)+a.sc(12), a.sc(24))
		kc := RECT{x, cy - kh/2, x + kw, cy - kh/2 + kh}
		p.frame(kc, a.sc(5), th.card, th.line)
		col := th.text
		if a.keyErr[k.action] {
			col = th.red
		}
		p.text(key, kc, a.fontSmallB, col, dtCenter|dtVCenter|dtSingleLine)
		x = kc.Right + a.sc(6)
		w := p.measure(k.text, a.fontSmall)
		p.text(k.text, RECT{x, r.Top, x + w, r.Bottom}, a.fontSmall, th.muted, dtLeft|dtVCenter|dtSingleLine)
		x += w + a.sc(18)
	}
	p.text("Mouse in the top-left corner = emergency stop", RECT{x, r.Top, r.Right, r.Bottom},
		a.fontSmall, th.faint, dtRight|dtVCenter|dtSingleLine|dtEndEllipsis)
}
