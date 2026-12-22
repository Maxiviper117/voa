package behavior

import (
	"math"
	"time"

	engine "github.com/Maxiviper117/voa/motion"
)

// PresencePhase distinguishes visual presence from interactive/open state.
type PresencePhase uint8

const (
	PresenceHidden PresencePhase = iota
	PresenceEntering
	PresenceVisible
	PresenceExiting
)

// Presence owns a single animated fraction. Reversals retain the current fraction;
// replacing or cancelling an animation retires its completion callback.
type Presence struct {
	Phase                PresencePhase
	Progress             float64
	start, duration, now time.Duration
	from, target         float64
	done                 func()
}

func NewPresence(open bool) *Presence {
	p := &Presence{}
	if open {
		p.Phase, p.Progress = PresenceVisible, 1
	}
	return p
}

func (p *Presence) Mounted() bool { return p.Phase != PresenceHidden }
func (p *Presence) Open() bool    { return p.Phase == PresenceEntering || p.Phase == PresenceVisible }
func (p *Presence) Active() bool  { return p.Phase == PresenceEntering || p.Phase == PresenceExiting }

// Advance updates presence using a monotonic caller-supplied clock. A stale sample
// is ignored, not allowed to restart a completed transition.
func (p *Presence) Advance(now time.Duration) bool {
	if now < p.now {
		return false
	}
	p.now = now
	if !p.Active() {
		return false
	}
	t := Clamp(float64(now-p.start)/float64(p.duration), 0, 1)
	old := p.Progress
	// smoothstep, zero slope at endpoints
	ease := t * t * (3 - 2*t)
	p.Progress = p.from + (p.target-p.from)*ease
	if t >= 1 {
		p.finish()
		return true
	}
	return p.Progress != old
}

func (p *Presence) finish() {
	p.Progress = p.target
	if p.target == 0 {
		p.Phase = PresenceHidden
	} else {
		p.Phase = PresenceVisible
	}
	cb := p.done
	p.done = nil
	if cb != nil {
		cb()
	}
}

func (p *Presence) begin(open bool, now, duration time.Duration, reduced bool, done func()) {
	if now < p.now {
		now = p.now
	}
	// Update prior motion without delivering obsolete completion callbacks.
	p.done = nil
	p.Advance(now)
	p.from, p.target = p.Progress, 0
	p.Phase = PresenceExiting
	if open {
		p.target = 1
		p.Phase = PresenceEntering
	}
	p.start, p.duration, p.done = now, duration, done
	if reduced || duration <= 0 || p.from == p.target {
		p.finish()
	}
}

func AnimateIn(p *Presence, now, duration time.Duration, reduced bool, done func()) {
	p.begin(true, now, duration, reduced, done)
}
func AnimateOut(p *Presence, now, duration time.Duration, reduced bool, done func()) {
	p.begin(false, now, duration, reduced, done)
}

// Cancel freezes at the nearest stable endpoint, with no stale completion callback.
func (p *Presence) Cancel(now time.Duration) {
	p.done = nil
	p.Advance(now)
	p.target = 0
	if p.Progress >= .5 {
		p.target = 1
	}
	p.finish()
}

// Panel combines measured height and visibility with trigger focus recovery.
// Renderer adapters apply Height and visibility state to their actual slots.
type Panel struct {
	Presence       *Presence
	Height         float64
	MeasuredHeight float64
	RestoreFocus   func()
}

func BindPanel(open bool, height float64, restoreFocus func()) *Panel {
	p := &Panel{Presence: NewPresence(open), RestoreFocus: restoreFocus}
	p.Measure(height)
	return p
}
func (p *Panel) Measure(height float64) {
	if height < 0 || math.IsNaN(height) || math.IsInf(height, 0) {
		return
	}
	p.MeasuredHeight = height
	p.Height = height * p.Presence.Progress
}
func (p *Panel) SetOpen(open bool, now, duration time.Duration, reduced bool, focusWithin bool, done func()) {
	if !open && p.Presence.Open() && focusWithin && p.RestoreFocus != nil {
		p.RestoreFocus()
	}
	p.Presence.begin(open, now, duration, reduced, func() {
		p.Height = p.MeasuredHeight * p.Presence.Progress
		if done != nil {
			done()
		}
	})
	p.Height = p.MeasuredHeight * p.Presence.Progress
}
func (p *Panel) Advance(now time.Duration) bool {
	changed := p.Presence.Advance(now)
	p.Height = p.MeasuredHeight * p.Presence.Progress
	return changed
}

// HiddenState is renderer-neutral metadata, not DOM hidden/ARIA attributes.
type HiddenState struct{ Visible, Mounted, Interactive, Searchable bool }

func HiddenAttrs(p *Presence, findable bool) HiddenState {
	return HiddenState{Visible: p.Progress > 0, Mounted: p.Mounted(), Interactive: p.Open(), Searchable: p.Open() || findable}
}

// Findable models explicit app-level search/reveal; the app supplies matching and
// reveal callbacks. This does not claim operating-system or browser find support.
type Findable struct {
	Match  func(string) bool
	Reveal func()
}

func BindFindable(match func(string) bool, reveal func()) Findable { return Findable{match, reveal} }
func (f Findable) Find(query string) bool {
	if query == "" || f.Match == nil || f.Reveal == nil || !f.Match(query) {
		return false
	}
	f.Reveal()
	return true
}
func SupportsHiddenUntilFound() bool { return false }

// VelocityTracker estimates recent pointer velocity from monotonic samples.
// Duplicate timestamps replace the last sample. Long gaps discard old samples.
type velocitySample struct {
	at    time.Duration
	point Point
}
type VelocityTracker struct {
	horizon time.Duration
	samples []velocitySample
}

func CreateVelocityTracker(horizon time.Duration) *VelocityTracker {
	if horizon <= 0 {
		horizon = 100 * time.Millisecond
	}
	return &VelocityTracker{horizon: horizon}
}
func (v *VelocityTracker) Reset() { v.samples = nil }
func (v *VelocityTracker) Add(at time.Duration, point Point) bool {
	if math.IsNaN(point.X) || math.IsNaN(point.Y) || math.IsInf(point.X, 0) || math.IsInf(point.Y, 0) {
		return false
	}
	n := len(v.samples)
	if n > 0 && at < v.samples[n-1].at {
		return false
	}
	if n > 0 && at == v.samples[n-1].at {
		v.samples[n-1].point = point
	} else {
		v.samples = append(v.samples, velocitySample{at, point})
	}
	cutoff := at - v.horizon
	i := 0
	for i < len(v.samples)-1 && v.samples[i].at < cutoff {
		i++
	}
	v.samples = append(v.samples[:0], v.samples[i:]...)
	return true
}
func (v *VelocityTracker) Velocity(now time.Duration) Point {
	n := len(v.samples)
	if n < 2 || now < v.samples[n-1].at || now-v.samples[n-1].at >= v.horizon {
		return Point{}
	}
	a, b := v.samples[0], v.samples[n-1]
	dt := (b.at - a.at).Seconds()
	if dt <= 0 {
		return Point{}
	}
	return Point{(b.point.X - a.point.X) / dt, (b.point.Y - a.point.Y) / dt}
}

// ProjectDistance gives the signed displacement for exponential damping, in
// distance units when velocity is units/sec and friction is inverse seconds.
func ProjectDistance(velocity, friction float64) float64 {
	if friction <= 0 || math.IsNaN(friction) || math.IsInf(friction, 0) || math.IsNaN(velocity) || math.IsInf(velocity, 0) {
		return 0
	}
	return velocity / friction
}

// SolveSpring delegates to Voa's analytic damped oscillator, preserving velocity.
func SolveSpring(position, velocity, target float64, elapsed time.Duration, spring engine.Spring) (float64, float64) {
	if elapsed <= 0 || spring.Stiffness <= 0 || spring.Damping <= 0 || spring.Mass <= 0 {
		return position, velocity
	}
	for _, v := range []float64{position, velocity, target, spring.Stiffness, spring.Damping, spring.Mass} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return position, velocity
		}
	}
	e := engine.New()
	t := e.Track(position)
	t.Drag(position, velocity)
	t.To(target, spring)
	e.AdvanceTo(elapsed)
	return t.Value(), t.Velocity()
}

// RubberBand is a continuous, monotonic resistance curve outside [low,high].
// extent controls the asymptotic extra travel; coefficient controls initial slope.
func RubberBand(value, low, high, extent, coefficient float64) float64 {
	if high < low {
		high = low
	}
	if value >= low && value <= high {
		return value
	}
	if extent <= 0 || coefficient <= 0 {
		return Clamp(value, low, high)
	}
	edge := low
	if value > high {
		edge = high
	}
	d := value - edge
	return edge + math.Copysign(extent*(1-1/(1+math.Abs(d)*coefficient/extent)), d)
}

// SectorOf returns the nearest angular sector (0 points right, screen y positive
// points down). A zero/short stroke or invalid count has no sector (-1).
func SectorOf(delta Point, sectors int, deadZone float64) int {
	if sectors <= 0 || math.Hypot(delta.X, delta.Y) <= math.Max(0, deadZone) || math.IsNaN(delta.X) || math.IsNaN(delta.Y) {
		return -1
	}
	a := math.Atan2(delta.Y, delta.X)
	step := 2 * math.Pi / float64(sectors)
	i := int(math.Floor(a/step + .5))
	return (i%sectors + sectors) % sectors
}
