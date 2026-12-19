//go:build windows

package main

import (
	"fmt"
	"runtime"
	"sync"
	"time"
	"unsafe"
)

type Mode int

const (
	ModeOnce  Mode = 0 // one click per color change
	ModeBurst Mode = 1 // keep clicking for BurstSeconds after a color change
	ModeTimer Mode = 2 // plain auto clicker: click every TimerInterval ms, ignore color
	// ModeSequence: the spots take turns, ignoring color. Each one clicks
	// SeqClicks times, SeqInterval ms apart, then the next spot starts
	// SeqDelay ms later. After the last spot it goes back to the first.
	ModeSequence Mode = 3
)

// readsColor reports whether the mode needs to sample the screen. The timer
// mode doesn't, which is why it's far lighter on the system.
func (m Mode) readsColor() bool { return m == ModeOnce || m == ModeBurst }

type ClickMethod int

const (
	// ClickHardware is a real mouse click (SendInput). It lands wherever the
	// cursor is, but clicking an inactive window activates it.
	ClickHardware ClickMethod = 0
	// ClickNoActivate moves the cursor to the spot, then delivers the click as
	// a window message so the window is not brought to the front. Avoids the
	// window-switching that eats clicks when two windows are clicked in turn.
	ClickNoActivate ClickMethod = 1
)

type Settings struct {
	Mode          Mode        `json:"mode"`
	BurstSeconds  int         `json:"burstSeconds"`
	BurstInterval int         `json:"burstIntervalMs"`
	TimerInterval int         `json:"timerIntervalMs"`
	SeqClicks     int         `json:"seqClicksPerSpot"`
	SeqInterval   int         `json:"seqIntervalMs"`
	SeqDelay      int         `json:"seqDelayMs"`
	Tolerance     int         `json:"tolerance"`
	AutoRearm     bool        `json:"autoRearm"`
	RearmDelay    int         `json:"rearmDelayMs"`
	RestoreMouse  bool        `json:"restoreMouse"`
	ClickMethod   ClickMethod `json:"clickMethod"`
	ShowMarkers   bool        `json:"showMarkers"`
	TopMost       bool        `json:"topMost"`
	PollMs        int         `json:"pollMs"`
	Theme         Theme       `json:"theme"`
}

type Theme int

const (
	ThemeAuto  Theme = 0 // follow the Windows light / dark setting
	ThemeLight Theme = 1
	ThemeDark  Theme = 2
)

func defaultSettings() Settings {
	return Settings{
		Mode:          ModeOnce,
		BurstSeconds:  30,
		BurstInterval: 50,
		TimerInterval: 100,
		SeqClicks:     1,
		SeqInterval:   100,
		SeqDelay:      500,
		Tolerance:     40,
		AutoRearm:     true,
		RearmDelay:    2000,
		RestoreMouse:  true,
		ShowMarkers:   true,
		PollMs:        1,
	}
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (s Settings) sanitized() Settings {
	s.BurstSeconds = clamp(s.BurstSeconds, 1, 3600)
	s.BurstInterval = clamp(s.BurstInterval, 1, 60000)
	s.TimerInterval = clamp(s.TimerInterval, 1, 600000)
	s.SeqClicks = clamp(s.SeqClicks, 1, 100000)
	s.SeqInterval = clamp(s.SeqInterval, 1, 600000)
	s.SeqDelay = clamp(s.SeqDelay, 0, 600000)
	s.Tolerance = clamp(s.Tolerance, 0, 255)
	s.RearmDelay = clamp(s.RearmDelay, 0, 600000)
	s.PollMs = clamp(s.PollMs, 0, 1000)
	if s.Mode != ModeBurst && s.Mode != ModeTimer && s.Mode != ModeSequence {
		s.Mode = ModeOnce
	}
	if s.ClickMethod != ClickNoActivate {
		s.ClickMethod = ClickHardware
	}
	if s.Theme != ThemeLight && s.Theme != ThemeDark {
		s.Theme = ThemeAuto
	}
	return s
}

type RGB struct{ R, G, B uint8 }

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// diff is the largest per-channel difference, 0-255.
func (c RGB) diff(o RGB) int {
	return max(absDiff(c.R, o.R), absDiff(c.G, o.G), absDiff(c.B, o.B))
}

func (c RGB) hex() string      { return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B) }
func (c RGB) colorref() uint32 { return rgb(c.R, c.G, c.B) }

type SpotState int

const (
	StStopped SpotState = iota
	StArming            // waiting to record the starting color
	StWatching
	StBursting
	StDone    // fired and auto re-arm is off
	StTicking // timer mode: clicking on a fixed interval
	StOff     // switched off by the user: not watched, not clicked
	StQueued  // sequence mode: takes part, waiting for (or having) its turn
)

type Spot struct {
	Name    string // what the user calls it, "" for none
	Watch   POINT
	Click   POINT
	Same    bool // click exactly where we watch
	Enabled bool // switched on in the list

	state     SpotState
	base      RGB
	now       RGB
	hasNow    bool
	clicks    int
	until     time.Time // arming: when to record the color; bursting: when to stop
	nextClick time.Time
	lastClick time.Time
}

func (s *Spot) clickPoint() POINT {
	if s.Same {
		return s.Watch
	}
	return s.Click
}

type Stats struct {
	Scans       uint64
	ScanAvg     time.Duration
	LastReact   time.Duration
	TotalClicks int
}

type Engine struct {
	mu      sync.Mutex
	spots   []*Spot
	set     Settings
	running bool
	stopMsg string
	stats   Stats
	stop    chan struct{}
	done    chan struct{}
	onStop  func() // called from the engine goroutine when it stops itself

	mode    Mode      // the mode the spots were last set up for
	seq     *Spot     // sequence mode: the spot whose turn it is (nil: all off)
	seqDone int       // clicks it has made this turn
	seqNext time.Time // when the next sequence click is due
}

func (e *Engine) Running() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running
}

func (e *Engine) SetSettings(s Settings) {
	e.mu.Lock()
	e.set = s.sanitized()
	e.mu.Unlock()
}

func (e *Engine) Start() {
	e.mu.Lock()
	if e.running {
		e.mu.Unlock()
		return
	}
	for _, s := range e.spots {
		s.clicks = 0
	}
	e.running, e.stopMsg, e.stats = true, "", Stats{}
	e.prepare(e.set.Mode, time.Now())
	e.stop, e.done = make(chan struct{}), make(chan struct{})
	stop, done := e.stop, e.done
	e.mu.Unlock()
	go e.loop(stop, done)
}

func (e *Engine) Stop(msg string) {
	e.mu.Lock()
	if !e.running {
		e.mu.Unlock()
		return
	}
	stop, done := e.stop, e.done
	e.mu.Unlock()
	close(stop)
	<-done
	e.mu.Lock()
	e.markStopped(msg)
	e.mu.Unlock()
}

func (e *Engine) markStopped(msg string) {
	e.running, e.stopMsg = false, msg
	for _, s := range e.spots {
		s.state = StStopped
	}
}

// prepare sets every spot up to start mode m at time now.
func (e *Engine) prepare(m Mode, now time.Time) {
	e.mode = m
	for _, s := range e.spots {
		e.ready(s, now)
	}
	e.seq, e.seqDone, e.seqNext = nil, 0, now
	if m == ModeSequence {
		e.seq = e.nextInTurn(nil)
	}
}

// ready puts a spot into the starting state for the current mode, to begin at
// time at: the first timer click, or when the color modes record its starting
// color.
func (e *Engine) ready(s *Spot, at time.Time) {
	switch {
	case !e.running:
		s.state = StStopped
	case !s.Enabled:
		s.state = StOff
	case e.mode == ModeTimer:
		s.state, s.nextClick = StTicking, at
	case e.mode == ModeSequence:
		s.state = StQueued
	default:
		s.state, s.until = StArming, at
	}
}

// armSpot gets a spot that was just added or switched on ready to join in
// after delay. In the color modes it records a fresh starting color then.
func (e *Engine) armSpot(s *Spot, delay time.Duration) {
	e.ready(s, time.Now().Add(delay))
}

// SetEnabled switches spot i on or off. Call with e.mu held.
func (e *Engine) SetEnabled(i int, on bool) {
	if i < 0 || i >= len(e.spots) {
		return
	}
	s := e.spots[i]
	s.Enabled = on
	if !on {
		e.passTurn(s)
	}
	e.armSpot(s, 100*time.Millisecond)
}

// Remove deletes spot i. Call with e.mu held.
func (e *Engine) Remove(i int) {
	if i < 0 || i >= len(e.spots) {
		return
	}
	e.passTurn(e.spots[i])
	e.spots = append(e.spots[:i], e.spots[i+1:]...)
}

// passTurn moves the sequence on if it's s's turn, because s is being
// switched off or removed.
func (e *Engine) passTurn(s *Spot) {
	if e.seq != s {
		return
	}
	e.seq, e.seqDone = e.nextInTurn(s), 0
	if e.seq == s {
		e.seq = nil
	}
}

// nextInTurn returns the first switched-on spot after the given one, going
// round to the start of the list; nil if every spot is off.
func (e *Engine) nextInTurn(after *Spot) *Spot {
	start := 0
	for i, s := range e.spots {
		if s == after {
			start = i + 1
			break
		}
	}
	n := len(e.spots)
	for k := range n {
		if s := e.spots[(start+k)%n]; s.Enabled {
			return s
		}
	}
	return nil
}

// seqStep runs sequence mode at time now: if a click is due, it returns the
// point to click and moves the turn along.
func (e *Engine) seqStep(set Settings, now time.Time) (POINT, bool) {
	if now.Before(e.seqNext) {
		return POINT{}, false
	}
	if e.seq == nil || !e.seq.Enabled {
		e.seq, e.seqDone = e.nextInTurn(e.seq), 0
		if e.seq == nil { // every spot is off; look again shortly
			e.seqNext = now.Add(15 * time.Millisecond)
			return POINT{}, false
		}
	}
	s := e.seq
	s.clicks++
	s.lastClick = now
	e.seqDone++
	if e.seqDone < set.SeqClicks {
		e.seqNext = nextTick(e.seqNext, now, time.Duration(set.SeqInterval)*time.Millisecond)
	} else {
		e.seq, e.seqDone = e.nextInTurn(s), 0
		e.seqNext = nextTick(e.seqNext, now, time.Duration(set.SeqDelay)*time.Millisecond)
	}
	return s.clickPoint(), true
}

// nextTick schedules the click after one due at prev, keeping a steady beat
// unless the loop has fallen behind.
func nextTick(prev, now time.Time, interval time.Duration) time.Time {
	next := prev.Add(interval)
	if next.Before(now) {
		next = now.Add(interval)
	}
	return next
}

func (e *Engine) afterFire(s *Spot, now time.Time) {
	if e.set.AutoRearm {
		s.state, s.until = StArming, now.Add(time.Duration(e.set.RearmDelay)*time.Millisecond)
	} else {
		s.state = StDone
	}
}

func (e *Engine) loop(stop, done chan struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	timeBeginPeriod(1)
	defer timeEndPeriod(1)
	raiseThreadPriority()

	smp := newSampler()
	defer smp.close()

	var targets []POINT
	for {
		select {
		case <-stop:
			close(done)
			return
		default:
		}

		cur := getCursorPos()
		if cur.X >= 0 && cur.X <= 1 && cur.Y >= 0 && cur.Y <= 1 {
			e.mu.Lock()
			e.markStopped("Emergency stop: mouse was moved into the top-left corner.")
			cb := e.onStop
			e.mu.Unlock()
			close(done)
			if cb != nil {
				cb()
			}
			return
		}

		e.mu.Lock()
		set := e.set
		scanStart := time.Now()
		if set.Mode != e.mode { // the mode was changed while running
			if set.Mode.readsColor() && e.mode.readsColor() {
				e.mode = set.Mode // spots carry on watching
			} else {
				e.prepare(set.Mode, scanStart)
			}
		}
		var detectedAt time.Time
		targets = targets[:0]
		// nextWake tracks the soonest timer or sequence click, so the loop can
		// sleep until then instead of spinning.
		nextWake := scanStart.Add(time.Hour)
		if set.Mode == ModeSequence {
			if p, ok := e.seqStep(set, scanStart); ok {
				targets = append(targets, p)
			}
			nextWake = e.seqNext
		}
		for _, s := range e.spots {
			if !s.Enabled || set.Mode == ModeSequence {
				continue
			}
			if set.Mode == ModeTimer {
				interval := time.Duration(set.TimerInterval) * time.Millisecond
				if !scanStart.Before(s.nextClick) {
					targets = append(targets, s.clickPoint())
					s.clicks++
					s.lastClick = scanStart
					s.nextClick = nextTick(s.nextClick, scanStart, interval)
				}
				if s.nextClick.Before(nextWake) {
					nextWake = s.nextClick
				}
				continue
			}
			c := smp.at(s.Watch.X, s.Watch.Y)
			s.now, s.hasNow = c, true
			switch s.state {
			case StArming:
				if !scanStart.Before(s.until) {
					s.base, s.state = c, StWatching
				}
			case StWatching:
				if c.diff(s.base) > set.Tolerance {
					if detectedAt.IsZero() {
						detectedAt = time.Now()
					}
					targets = append(targets, s.clickPoint())
					s.clicks++
					s.lastClick = scanStart
					if set.Mode == ModeBurst {
						interval := time.Duration(set.BurstInterval) * time.Millisecond
						s.state = StBursting
						s.until = scanStart.Add(time.Duration(set.BurstSeconds) * time.Second)
						s.nextClick = scanStart.Add(interval)
					} else {
						e.afterFire(s, scanStart)
					}
				}
			case StBursting:
				if !scanStart.Before(s.until) {
					e.afterFire(s, scanStart)
				} else if !scanStart.Before(s.nextClick) {
					targets = append(targets, s.clickPoint())
					s.clicks++
					s.lastClick = scanStart
					s.nextClick = nextTick(s.nextClick, scanStart, time.Duration(set.BurstInterval)*time.Millisecond)
				}
			}
		}
		scanDur := time.Since(scanStart)
		e.stats.Scans++
		if e.stats.ScanAvg == 0 {
			e.stats.ScanAvg = scanDur
		} else {
			e.stats.ScanAvg = (e.stats.ScanAvg*31 + scanDur) / 32
		}
		e.mu.Unlock()

		if len(targets) > 0 {
			clickAll(targets, set.RestoreMouse, cur, set.ClickMethod)
			e.mu.Lock()
			e.stats.TotalClicks += len(targets)
			if !detectedAt.IsZero() {
				e.stats.LastReact = time.Since(detectedAt)
			}
			e.mu.Unlock()
		}

		if !set.Mode.readsColor() {
			// Sleep until the next click is due, but wake at least every 15 ms
			// so Stop and the corner emergency-stop stay responsive. No screen
			// is read in these modes, so idle cost is near zero.
			wait := time.Until(nextWake)
			time.Sleep(clampDur(wait, time.Millisecond, 15*time.Millisecond))
		} else if set.PollMs <= 0 {
			runtime.Gosched()
		} else {
			time.Sleep(time.Duration(set.PollMs) * time.Millisecond)
		}
	}
}

func clampDur(d, lo, hi time.Duration) time.Duration {
	if d < lo {
		return lo
	}
	if d > hi {
		return hi
	}
	return d
}

// absCoord maps a screen pixel to SendInput's 0..65535 virtual-desktop range.
func absCoord(v, origin, size int32) int32 {
	if size <= 1 {
		return 0
	}
	n := (int64(v-origin)*65536 + int64(size) - 1) / int64(size)
	return int32(max(0, min(n, 65535)))
}

func clickAll(pts []POINT, restore bool, orig POINT, method ClickMethod) {
	if method == ClickNoActivate {
		noActivateClicks(pts, restore, orig)
		return
	}
	hardwareClicks(pts, restore, orig)
}

// hardwareClicks clicks every point in one SendInput call, so the clicks land
// back to back (well under a millisecond apart) and can't be interleaved
// with the user's own mouse movement.
func hardwareClicks(pts []POINT, restore bool, orig POINT) {
	vs := virtualScreen()
	w, h := vs.Right-vs.Left, vs.Bottom-vs.Top
	ev := func(p POINT, flags uint32) INPUT {
		return INPUT{Type: inputMouse, Mi: MOUSEINPUT{
			Dx:      absCoord(p.X, vs.Left, w),
			Dy:      absCoord(p.Y, vs.Top, h),
			DwFlags: mouseeventfMove | mouseeventfAbsolute | mouseeventfVirtualDsk | flags,
		}}
	}
	in := make([]INPUT, 0, len(pts)*3+1)
	for _, p := range pts {
		in = append(in, ev(p, 0), ev(p, mouseeventfLeftDown), ev(p, mouseeventfLeftUp))
	}
	if restore {
		in = append(in, ev(orig, 0))
	}
	sendInput(in)
}

// noActivateClicks handles one spot at a time: it moves the real cursor onto
// the spot (so a game that reads the live cursor position clicks the right
// place), then delivers the click as a window message instead of a hardware
// press, which does not bring the window to the front. Because two windows are
// never activated in turn, neither one steals focus and clicks aren't eaten.
// The message is sent synchronously so the window processes it while the cursor
// is still on the spot, before we move on to the next one.
func noActivateClicks(pts []POINT, restore bool, orig POINT) {
	for _, p := range pts {
		hwnd := windowFromPoint(p)
		if hwnd == 0 || !isWindow(hwnd) {
			continue
		}
		setCursorPos(p)
		client := p
		screenToClient(hwnd, &client)
		lp := uintptr(uint32(client.X)&0xFFFF) | uintptr(uint32(client.Y)&0xFFFF)<<16
		sendClickMessage(hwnd, wmMouseMove, 0, lp)
		sendClickMessage(hwnd, wmLButtonDown, mkLButton, lp)
		sendClickMessage(hwnd, wmLButtonUp, 0, lp)
	}
	if restore {
		setCursorPos(orig)
	}
}

// sampler reads the average color of the 3x3 pixels around a screen point.
// Each instance must be used from a single OS thread.
type sampler struct {
	screen, mem, bmp, old uintptr
	bits                  unsafe.Pointer
}

func newSampler() *sampler {
	s := &sampler{screen: getDC(0)}
	s.mem = createCompatibleDC(s.screen)
	bi := BITMAPINFOHEADER{BiWidth: 3, BiHeight: -3, BiPlanes: 1, BiBitCount: 32}
	bi.BiSize = uint32(unsafe.Sizeof(bi))
	r, _, _ := pCreateDIBSection.Call(s.mem, uintptr(unsafe.Pointer(&bi)), dibRGBColors, uintptr(unsafe.Pointer(&s.bits)), 0, 0)
	s.bmp = r
	s.old = selectObject(s.mem, s.bmp)
	return s
}

func (s *sampler) at(x, y int32) RGB {
	if s.bits == nil {
		return RGB{}
	}
	bitBlt(s.mem, 0, 0, 3, 3, s.screen, x-1, y-1)
	pGdiFlush.Call()
	px := unsafe.Slice((*uint32)(s.bits), 9)
	var r, g, b uint32
	for _, p := range px {
		b += p & 0xFF
		g += (p >> 8) & 0xFF
		r += (p >> 16) & 0xFF
	}
	return RGB{uint8(r / 9), uint8(g / 9), uint8(b / 9)}
}

func (s *sampler) close() {
	selectObject(s.mem, s.old)
	deleteObject(s.bmp)
	deleteDC(s.mem)
	releaseDC(0, s.screen)
}
