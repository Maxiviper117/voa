package behavior

import (
	engine "github.com/Maxiviper117/voa/motion"
	"math"
	"testing"
	"time"
)

func nearMotion(a, b float64) bool { return math.Abs(a-b) < 1e-8 }
func TestPresenceReversalAndCancellation(t *testing.T) {
	p := NewPresence(false)
	old, newDone := 0, 0
	AnimateIn(p, 0, time.Second, false, func() { old++ })
	if !p.Open() || !p.Mounted() || !p.Active() {
		t.Fatal(p)
	}
	p.Advance(time.Second / 2)
	if !nearMotion(p.Progress, .5) {
		t.Fatal(p.Progress)
	}
	AnimateOut(p, time.Second/2, time.Second, false, func() { newDone++ })
	if !nearMotion(p.Progress, .5) || p.Open() || !p.Mounted() {
		t.Fatal("lost progress or focus during exit")
	}
	p.Advance(time.Second)
	if !nearMotion(p.Progress, .25) {
		t.Fatal(p.Progress)
	}
	p.Advance(2 * time.Second)
	p.Advance(3 * time.Second)
	if old != 0 || newDone != 1 || p.Mounted() || p.Progress != 0 {
		t.Fatal(old, newDone, p)
	}
	AnimateIn(p, 3*time.Second, time.Second, false, func() { old++ })
	p.Cancel(3250 * time.Millisecond)
	if p.Active() || old != 0 {
		t.Fatal("cancel")
	}
	AnimateIn(p, 4*time.Second, time.Second, true, func() { old++ })
	if !p.Mounted() || p.Progress != 1 || old != 1 || p.Active() {
		t.Fatal("reduced motion")
	}
	if p.Advance(time.Second) {
		t.Fatal("stale time")
	}
}
func TestPanelAndFindable(t *testing.T) {
	restored := 0
	p := BindPanel(true, 120, func() { restored++ })
	p.SetOpen(false, 0, time.Second, false, true, nil)
	if restored != 1 || p.Height != 120 || HiddenAttrs(p.Presence, true).Interactive {
		t.Fatal("exit focus")
	}
	p.Advance(time.Second / 2)
	if p.Height != 60 {
		t.Fatal(p.Height)
	}
	p.Measure(160)
	if p.Height != 80 {
		t.Fatal("live height")
	}
	p.SetOpen(true, time.Second/2, time.Second, true, false, nil)
	if p.Height != 160 || !HiddenAttrs(p.Presence, false).Interactive {
		t.Fatal("reduced motion")
	}
	p.SetOpen(false, time.Second, time.Second, true, false, nil)
	state := HiddenAttrs(p.Presence, true)
	if state.Mounted || state.Interactive || !state.Searchable {
		t.Fatal(state)
	}
	f := BindFindable(func(q string) bool { return q == "test" }, func() { p.SetOpen(true, 2*time.Second, 0, true, false, nil) })
	if f.Find("no") || !f.Find("test") || p.Height != 160 || SupportsHiddenUntilFound() {
		t.Fatal("findable")
	}
}
func TestVelocityGestureMath(t *testing.T) {
	v := CreateVelocityTracker(100 * time.Millisecond)
	v.Add(0, Point{0, 0})
	v.Add(50*time.Millisecond, Point{5, 10})
	v.Add(50*time.Millisecond, Point{10, 20})
	if got := v.Velocity(50 * time.Millisecond); got != (Point{200, 400}) {
		t.Fatal(got)
	}
	if v.Add(0, Point{}) || v.Velocity(150*time.Millisecond) != (Point{}) {
		t.Fatal("stale sample")
	}
	v.Add(time.Second, Point{100, 100})
	if v.Velocity(time.Second) != (Point{}) {
		t.Fatal("long gap")
	}
	if ProjectDistance(-100, 5) != -20 || ProjectDistance(1, 0) != 0 {
		t.Fatal("projection")
	}
	x, vel := SolveSpring(0, 0, 1, 200*time.Millisecond, engine.DefaultSpring)
	if !(x > 0 && x < 1.2) || math.IsNaN(vel) {
		t.Fatal(x, vel)
	}
	a := RubberBand(200, 0, 100, 50, .5)
	b := RubberBand(300, 0, 100, 50, .5)
	if !(a > 100 && b > a && b < 150) || RubberBand(20, 0, 100, 50, .5) != 20 {
		t.Fatal(a, b)
	}
	for _, tt := range []struct {
		p    Point
		want int
	}{{Point{1, 0}, 0}, {Point{0, 1}, 1}, {Point{-1, 0}, 2}, {Point{0, -1}, 3}, {Point{}, -1}} {
		if got := SectorOf(tt.p, 4, .1); got != tt.want {
			t.Fatal(tt, got)
		}
	}
}
