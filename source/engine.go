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
	Tolerance     int         `json:"tolerance"`
	AutoRearm     bool        `json:"autoRearm"`
	RearmDelay    int         `json:"rearmDelayMs"`
	RestoreMouse  bool        `json:"restoreMouse"`
	ClickMethod   ClickMethod `json:"clickMethod"`
	ShowMarkers   bool        `json:"showMarkers"`
	TopMost       bool        `json:"topMost"`
	PollMs        int         `json:"pollMs"`
}

func defaultSettings() Settings {
	return Settings{
		Mode:          ModeOnce,
		BurstSeconds:  30,
		BurstInterval: 50,
		TimerInterval: 100,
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
	s.Tolerance = clamp(s.Tolerance, 0, 255)
	s.RearmDelay = clamp(s.RearmDelay, 0, 600000)
	s.PollMs = clamp(s.PollMs, 0, 1000)
	if s.Mode != ModeBurst && s.Mode != ModeTimer {
		s.Mode = ModeOnce
	}
	if s.ClickMethod != ClickNoActivate {
		s.ClickMethod = ClickHardware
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
)

type Spot struct {
	Watch POINT
	Click POINT
	Same  bool // click exactly where we watch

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
	now := time.Now()
	timer := e.set.Mode == ModeTimer
	for _, s := range e.spots {
		s.clicks = 0
		if timer {
			s.state, s.nextClick = StTicking, now // first click right away
		} else {
			s.state, s.until = StArming, now
		}
	}
	e.running, e.stopMsg, e.stats = true, "", Stats{}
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

// armSpot makes a spot record a fresh starting color after delay.
func (e *Engine) armSpot(s *Spot, delay time.Duration) {
	if e.running {
		s.state, s.until = StArming, time.Now().Add(delay)
	} else {
		s.state = StStopped
	}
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
		var detectedAt time.Time
		targets = targets[:0]
		// nextWake tracks the soonest timer-mode click, so the loop can sleep
		// until then instead of spinning.
		nextWake := scanStart.Add(time.Hour)
		for _, s := range e.spots {
			if set.Mode == ModeTimer {
				if s.state != StTicking { // switched into timer mode while running
					s.state, s.nextClick = StTicking, scanStart
				}
				interval := time.Duration(set.TimerInterval) * time.Millisecond
				if !scanStart.Before(s.nextClick) {
					targets = append(targets, s.clickPoint())
					s.clicks++
					s.lastClick = scanStart
					s.nextClick = s.nextClick.Add(interval)
					if s.nextClick.Before(scanStart) {
						s.nextClick = scanStart.Add(interval)
					}
				}
				if s.nextClick.Before(nextWake) {
					nextWake = s.nextClick
				}
				continue
			}
			if s.state == StTicking { // switched out of timer mode while running
				s.state, s.until = StArming, scanStart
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
					interval := time.Duration(set.BurstInterval) * time.Millisecond
					s.nextClick = s.nextClick.Add(interval)
					if s.nextClick.Before(scanStart) {
						s.nextClick = scanStart.Add(interval)
					}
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

		if set.Mode == ModeTimer {
			// Sleep until the next click is due, but wake at least every 15 ms
			// so Stop and the corner emergency-stop stay responsive. No screen
			// is read in this mode, so idle cost is near zero.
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
