package motion

import (
	"math"
	"sort"
	"time"
)

type Spring struct{ Stiffness, Damping, Mass float64 }

var DefaultSpring = Spring{280, 24, 1}

type Ease int

const (
	Linear Ease = iota
	EaseOut
	EaseInOut
)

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
type Engine struct {
	Now           time.Duration
	tracks        map[*Track]struct{}
	queue         []scheduled
	ReducedMotion bool
}

func New() *Engine { return &Engine{tracks: map[*Track]struct{}{}} }
func (e *Engine) Track(v float64) *Track {
	t := &Track{engine: e, value: v, target: v}
	e.tracks[t] = struct{}{}
	return t
}
func (t *Track) Value() float64    { return t.value }
func (t *Track) Velocity() float64 { return t.velocity }
func (t *Track) Active() bool      { return !t.disposed && t.mode != 0 }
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
func (t *Track) Set(v float64)            { t.invalidate(); t.value = v; t.target = v; t.velocity = 0; t.mode = 0 }
func (t *Track) Drag(v, velocity float64) { t.Set(v); t.velocity = velocity }
func (t *Track) To(v float64, s Spring)   { t.invalidate(); t.begin(Cue{Target: v, Spring: &s}) }
func (t *Track) Tween(v float64, d time.Duration, e Ease) {
	t.invalidate()
	t.begin(Cue{Target: v, Duration: d, Ease: e})
}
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
func Flip(oldX, oldY, newX, newY float64) (float64, float64) { return oldX - newX, oldY - newY }
