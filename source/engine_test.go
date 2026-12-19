//go:build windows

package main

import (
	"testing"
	"time"
)

// seqEngine builds a running engine in sequence mode with spots at x = 0, 1, 2...
func seqEngine(set Settings, enabled ...bool) (*Engine, time.Time) {
	e := &Engine{set: set.sanitized(), running: true}
	for i, on := range enabled {
		e.spots = append(e.spots, &Spot{Watch: POINT{int32(i), 0}, Same: true, Enabled: on})
	}
	t0 := time.Unix(1000, 0)
	e.prepare(ModeSequence, t0)
	return e, t0
}

// clicksAt steps the engine at each millisecond offset and returns which
// spot (by x) was clicked at each one, -1 for none.
func clicksAt(e *Engine, t0 time.Time, offsets ...int) []int {
	var got []int
	for _, ms := range offsets {
		p, ok := e.seqStep(e.set, t0.Add(time.Duration(ms)*time.Millisecond))
		if !ok {
			got = append(got, -1)
			continue
		}
		got = append(got, int(p.X))
	}
	return got
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSequenceTakesTurns(t *testing.T) {
	set := defaultSettings()
	set.SeqClicks, set.SeqInterval, set.SeqDelay = 2, 100, 500
	e, t0 := seqEngine(set, true, true, true)
	// Spot 0 clicks at 0 and 100, spot 1 at 600 and 700, spot 2 at 1200 and
	// 1300, then back to spot 0 at 1800. Nothing in between.
	got := clicksAt(e, t0, 0, 50, 100, 599, 600, 700, 1199, 1200, 1300, 1800)
	want := []int{0, -1, 0, -1, 1, 1, -1, 2, 2, 0}
	if !equal(got, want) {
		t.Fatalf("clicks = %v, want %v", got, want)
	}
	if c := e.spots[0].clicks; c != 3 {
		t.Errorf("spot 0 clicked %d times, want 3", c)
	}
}

func TestSequenceSkipsSpotsThatAreOff(t *testing.T) {
	set := defaultSettings()
	set.SeqClicks, set.SeqDelay = 1, 10
	e, t0 := seqEngine(set, false, true, false, true)
	got := clicksAt(e, t0, 0, 10, 20, 30)
	want := []int{1, 3, 1, 3}
	if !equal(got, want) {
		t.Fatalf("clicks = %v, want %v", got, want)
	}
	if e.spots[0].state != StOff || e.spots[1].state != StQueued {
		t.Errorf("states = %v, %v; want off, queued", e.spots[0].state, e.spots[1].state)
	}
}

func TestSequenceSwitchingOffMidTurn(t *testing.T) {
	set := defaultSettings()
	set.SeqClicks, set.SeqInterval, set.SeqDelay = 3, 10, 100
	e, t0 := seqEngine(set, true, true)
	clicksAt(e, t0, 0) // spot 0 has its first click
	e.SetEnabled(0, false)
	if e.seq != e.spots[1] || e.seqDone != 0 {
		t.Fatalf("turn didn't pass to spot 1 when spot 0 was switched off")
	}
	got := clicksAt(e, t0, 10, 20, 30, 130)
	want := []int{1, 1, 1, 1} // spot 1 alone: three clicks, a pause, again
	if !equal(got, want) {
		t.Fatalf("clicks = %v, want %v", got, want)
	}
}

func TestSequenceAllOff(t *testing.T) {
	set := defaultSettings()
	e, t0 := seqEngine(set, false, false)
	if got := clicksAt(e, t0, 0, 1000); !equal(got, []int{-1, -1}) {
		t.Fatalf("clicks = %v, want none", got)
	}
	e.SetEnabled(1, true)
	if got := clicksAt(e, t0, 2000); !equal(got, []int{1}) {
		t.Fatalf("after switching spot 1 on, clicks = %v, want [1]", got)
	}
}

func TestRemovingTheSpotWhoseTurnItIs(t *testing.T) {
	set := defaultSettings()
	set.SeqClicks, set.SeqInterval = 5, 10
	e, t0 := seqEngine(set, true, true, true)
	clicksAt(e, t0, 0, 10, 20, 30, 40, 540) // spot 1's turn has begun
	e.Remove(1)
	if e.seq != e.spots[1] { // the old spot 2, now at index 1
		t.Fatalf("after removing spot 1 the turn went to x=%d", e.seq.Watch.X)
	}
}

func TestDisabledSpotIsNotArmed(t *testing.T) {
	e := &Engine{set: defaultSettings(), running: true}
	e.spots = []*Spot{{Enabled: true}, {Enabled: false}}
	e.prepare(ModeTimer, time.Now())
	if e.spots[0].state != StTicking || e.spots[1].state != StOff {
		t.Fatalf("timer states = %v, %v; want ticking, off", e.spots[0].state, e.spots[1].state)
	}
	e.prepare(ModeOnce, time.Now())
	if e.spots[0].state != StArming || e.spots[1].state != StOff {
		t.Fatalf("color states = %v, %v; want arming, off", e.spots[0].state, e.spots[1].state)
	}
}
