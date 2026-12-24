package motion

import (
	"math"
	"sort"
	"time"
)

// Spring defines the stiffness, damping and mass of a spring transition.
type Spring struct{ Stiffness, Damping, Mass float64 }

// DefaultSpring provides the engine's standard spring parameters.
var DefaultSpring = Spring{280, 24, 1}

// Ease selects how tween progress maps to the interpolated value.
type Ease int

// Easing modes control how a tween progresses between its endpoints.
const (
	Linear Ease = iota
	EaseOut
	EaseInOut
)

// Track animates one scalar value and retains its velocity for retargeting.
type Track struct {
	engine                        *Engine
	value, velocity, target, from float64
	mode                          uint8
	start, duration               time.Duration
	ease                          Ease
	spring                        Spring
	generation                    uint64
	disposed                      bool
}

// Cue schedules a target change relative to the timeline start.
type Cue struct {
	After    time.Duration
	Target   float64
	Duration time.Duration
	Ease     Ease
	Spring   *Spring
}
type scheduled struct {
	at    time.Duration
	track *Track
	gen   uint64
	cue   Cue
}

// Engine advances registered tracks on a caller-supplied clock.
type Engine struct {
	Now           time.Duration
	tracks        map[*Track]struct{}
	queue         []scheduled
	ReducedMotion bool
}

// New creates an engine with no registered tracks.
func New() *Engine { return &Engine{tracks: map[*Track]struct{}{}} }

// Track registers a scalar track at its initial value.
func (e *Engine) Track(v float64) *Track {
	t := &Track{engine: e, value: v, target: v}
	e.tracks[t] = struct{}{}
	return t
}

// Value returns the most recently sampled position.
func (t *Track) Value() float64 { return t.value }

// Velocity returns the current rate of change of the track.
func (t *Track) Velocity() float64 { return t.velocity }

// Active reports whether the track still has motion to process.
func (t *Track) Active() bool { return !t.disposed && t.mode != 0 }
func (t *Track) invalidate() {
	if t.disposed {
		panic("disposed motion track")
	}
	t.generation++
	t.engine.prune(t)
}
func (e *Engine) prune(t *Track) {
	kept := e.queue[:0]
	for _, q := range e.queue {
		if q.track != t {
			kept = append(kept, q)
		}
	}
	e.queue = kept
}

// Set sets the position immediately and clears ongoing motion.
func (t *Track) Set(v float64) { t.invalidate(); t.value = v; t.target = v; t.velocity = 0; t.mode = 0 }

// Drag supplies a directly manipulated position and release velocity.
func (t *Track) Drag(v, velocity float64) { t.Set(v); t.velocity = velocity }

// To retargets the track using the supplied spring parameters.
func (t *Track) To(v float64, s Spring) { t.invalidate(); t.begin(Cue{Target: v, Spring: &s}) }

// Tween interpolates to a target over the given duration with the selected easing.
func (t *Track) Tween(v float64, d time.Duration, e Ease) {
	t.invalidate()
	t.begin(Cue{Target: v, Duration: d, Ease: e})
}

// Dispose removes the track from its engine.
func (t *Track) Dispose() {
	if t.disposed {
		return
	}
	t.invalidate()
	t.disposed = true
	t.mode = 0
	t.velocity = 0
	delete(t.engine.tracks, t)
}

// Timeline schedules target changes on the engine clock.
func (t *Track) Timeline(cues ...Cue) {
	for _, c := range cues {
		if c.After < 0 {
			panic("negative cue time")
		}
	}
	t.invalidate()
	for _, c := range cues {
		if c.Spring != nil {
			copySpring := *c.Spring
			c.Spring = &copySpring
		}
		t.engine.queue = append(t.engine.queue, scheduled{t.engine.Now + c.After, t, t.generation, c})
	}
	sort.SliceStable(t.engine.queue, func(i, j int) bool { return t.engine.queue[i].at < t.engine.queue[j].at })
	t.engine.AdvanceTo(t.engine.Now)
}
func (t *Track) begin(c Cue) {
	t.target = c.Target
	t.start = t.engine.Now
	t.from = t.value
	if t.engine.ReducedMotion || (c.Spring == nil && c.Duration <= 0) {
		t.value = t.target
		t.velocity = 0
		t.mode = 0
		return
	}
	if c.Spring != nil {
		s := *c.Spring
		if s.Stiffness <= 0 || s.Damping <= 0 || s.Mass <= 0 {
			panic("invalid spring")
		}
		t.spring = s
		t.mode = 1
		return
	}
	t.ease = c.Ease
	t.duration = c.Duration
	t.mode = 2
	t.velocity = 0
}

// AdvanceTo updates the engine and its tracks to the specified time.
func (e *Engine) AdvanceTo(at time.Duration) {
	if at < e.Now {
		panic("clock must not go backwards")
	}
	for len(e.queue) > 0 && e.queue[0].at <= at {
		q := e.queue[0]
		e.queue = e.queue[1:]
		e.advance(q.at)
		if !q.track.disposed && q.track.generation == q.gen {
			q.track.begin(q.cue)
		}
	}
	e.advance(at)
}
func (e *Engine) advance(at time.Duration) {
	dt := (at - e.Now).Seconds()
	e.Now = at
	for t := range e.tracks {
		if t.mode == 1 {
			t.value, t.velocity = stepSpring(t.value, t.velocity, t.target, dt, t.spring)
			if math.Abs(t.value-t.target) < .001 && math.Abs(t.velocity) < .001 {
				t.value = t.target
				t.velocity = 0
				t.mode = 0
			}
		}
		if t.mode == 2 {
			p := min(1, float64(at-t.start)/float64(t.duration))
			f, df := easeAt(t.ease, p)
			t.value = t.from + (t.target-t.from)*f
			t.velocity = (t.target - t.from) * df / t.duration.Seconds()
			if p >= 1 {
				t.value = t.target
				t.velocity = 0
				t.mode = 0
			}
		}
	}
}

// Active reports whether any registered track still has work to do.
func (e *Engine) Active() bool {
	if len(e.queue) > 0 {
		return true
	}
	for t := range e.tracks {
		if t.Active() {
			return true
		}
	}
	return false
}

// FrameDemand reports whether a sample is due at the supplied clock time.
// A running spring/tween requires a frame; a future timeline cue can sleep
// until its deadline. A negative delay means no scheduled work.
func (e *Engine) FrameDemand(at time.Duration) (sample bool, delay time.Duration) {
	for t := range e.tracks {
		if t.Active() {
			return true, 0
		}
	}
	if len(e.queue) == 0 {
		return false, -1
	}
	delay = e.queue[0].at - at
	if delay <= 0 {
		return true, 0
	}
	return false, delay
}

// Count returns the number of registered tracks.
func (e *Engine) Count() int { return len(e.tracks) }
func easeAt(e Ease, p float64) (float64, float64) {
	switch e {
	case EaseOut:
		q := 1 - p
		return 1 - q*q*q, 3 * q * q
	case EaseInOut:
		return p * p * (3 - 2*p), 6 * p * (1 - p)
	default:
		return p, 1
	}
}

// Exact solution of the damped harmonic oscillator, not Euler integration.
func stepSpring(x, v, target, dt float64, s Spring) (float64, float64) {
	if dt <= 0 {
		return x, v
	}
	y := x - target
	w := math.Sqrt(s.Stiffness / s.Mass)
	a := s.Damping / (2 * s.Mass)
	disc := w*w - a*a
	if math.Abs(disc) < 1e-9 {
		b := v + a*y
		exp := math.Exp(-a * dt)
		return target + (y+b*dt)*exp, (b - a*(y+b*dt)) * exp
	}
	if disc > 0 {
		d := math.Sqrt(disc)
		b := (v + a*y) / d
		sn, cs := math.Sincos(d * dt)
		exp := math.Exp(-a * dt)
		p := y*cs + b*sn
		return target + exp*p, exp * (-a*p - y*d*sn + b*d*cs)
	}
	d := math.Sqrt(-disc)
	r1, r2 := -a+d, -a-d
	c1 := (v - r2*y) / (r1 - r2)
	c2 := y - c1
	f1, f2 := math.Exp(r1*dt), math.Exp(r2*dt)
	return target + c1*f1 + c2*f2, c1*r1*f1 + c2*r2*f2
}

// Flip returns the translation that places a newly laid out item at its old position.
func Flip(oldX, oldY, newX, newY float64) (float64, float64) { return oldX - newX, oldY - newY }
