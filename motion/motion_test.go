package motion

import (
	"math"
	"testing"
	"time"
)

func TestInterruptPreservesMomentum(t *testing.T) {
	e := New()
	v := e.Track(0)
	v.To(100, DefaultSpring)
	e.AdvanceTo(60 * time.Millisecond)
	x, speed := v.Value(), v.Velocity()
	if speed <= 0 {
		t.Fatal("no motion")
	}
	v.To(-20, DefaultSpring)
	if v.Value() != x || v.Velocity() != speed {
		t.Fatal("jump at interruption")
	}
	e.AdvanceTo(3 * time.Second)
	if math.Abs(v.Value()+20) > .001 || v.Active() {
		t.Fatal(v.Value())
	}
}
func TestFrameRateIndependentSpring(t *testing.T) {
	for _, s := range []Spring{{100, 5, 1}, {100, 20, 1}, {100, 35, 1}} {
		a, b := New(), New()
		x, y := a.Track(0), b.Track(0)
		x.To(100, s)
		y.To(100, s)
		a.AdvanceTo(250 * time.Millisecond)
		for i := 1; i <= 50; i++ {
			b.AdvanceTo(time.Duration(i) * 5 * time.Millisecond)
		}
		if math.Abs(x.Value()-y.Value()) > 1e-7 || math.Abs(x.Velocity()-y.Velocity()) > 1e-7 {
			t.Fatal(x.Value(), y.Value())
		}
	}
}
func TestTimelineCancelAndDispose(t *testing.T) {
	e := New()
	a, b := e.Track(0), e.Track(0)
	a.Timeline(Cue{Target: 1, Duration: 100 * time.Millisecond}, Cue{After: 200 * time.Millisecond, Target: 2, Duration: 100 * time.Millisecond})
	b.Timeline(Cue{After: 200 * time.Millisecond, Target: 5, Duration: 100 * time.Millisecond})
	e.AdvanceTo(50 * time.Millisecond)
	a.To(8, DefaultSpring)
	b.Dispose()
	e.AdvanceTo(3 * time.Second)
	if a.Value() != 8 || b.Value() != 0 || e.Active() || e.Count() != 1 {
		t.Fatal(a.Value(), b.Value(), e.Count())
	}
}
func TestStaggerAndSnap(t *testing.T) {
	e := New()
	a, b := e.Track(0), e.Track(0)
	a.Timeline(Cue{Target: 1, Duration: 100 * time.Millisecond})
	b.Timeline(Cue{After: 100 * time.Millisecond, Target: 1, Duration: 100 * time.Millisecond})
	e.AdvanceTo(50 * time.Millisecond)
	if a.Value() != .5 || b.Value() != 0 {
		t.Fatal("stagger")
	}
	b.Drag(20, 100)
	b.To(40, DefaultSpring)
	if b.Value() != 20 || b.Velocity() != 100 {
		t.Fatal("snap continuity")
	}
}
func TestReducedMotionAndFlip(t *testing.T) {
	e := New()
	e.ReducedMotion = true
	a := e.Track(0)
	a.To(20, DefaultSpring)
	if a.Value() != 20 || a.Active() {
		t.Fatal("reduced motion")
	}
	x, y := Flip(10, 20, 30, 25)
	if 30+x != 10 || 25+y != 20 {
		t.Fatal("FLIP jumps")
	}
}

func TestFrameDemandSleepsForFutureCues(t *testing.T) {
	e := New()
	track := e.Track(0)
	track.Timeline(Cue{After: 50 * time.Millisecond, Target: 1})
	if !e.Active() {
		t.Fatal("scheduled cue lost")
	}
	if due, delay := e.FrameDemand(0); due || delay != 50*time.Millisecond {
		t.Fatal(due, delay)
	}
	if due, delay := e.FrameDemand(49 * time.Millisecond); due || delay != time.Millisecond {
		t.Fatal(due, delay)
	}
	if due, delay := e.FrameDemand(50 * time.Millisecond); !due || delay != 0 {
		t.Fatal(due, delay)
	}
	e.AdvanceTo(50 * time.Millisecond)
	if track.Value() != 1 {
		t.Fatal(track.Value())
	}
	if due, delay := e.FrameDemand(50 * time.Millisecond); due || delay >= 0 {
		t.Fatal(due, delay)
	}
	track.Tween(2, 25*time.Millisecond, Linear)
	if due, _ := e.FrameDemand(51 * time.Millisecond); !due {
		t.Fatal("active tween must redraw")
	}
	e.AdvanceTo(75 * time.Millisecond)
	if due, delay := e.FrameDemand(75 * time.Millisecond); due || delay >= 0 || track.Value() != 2 {
		t.Fatal(due, delay, track.Value())
	}
}
