package render

import "time"

const fallbackHz = 60

// Pacer schedules frame starts on a monotonic display-frequency grid. Idle
// windows draw only on demand; after a slow frame it skips expired slots instead
// of issuing a burst of catch-up frames. It is owned by the render thread.
type Pacer struct {
	interval time.Duration
	next     time.Duration
	armed    bool
	missed   uint64
}

// NewPacer uses the reported display frequency, or 60 Hz when unavailable.
func NewPacer(hz int) Pacer {
	p := Pacer{}
	p.SetRefreshRate(hz)
	return p
}

// SetRefreshRate changes the cadence if a display reports a new frequency.
// Resets the grid so a fresh frame can start promptly on the new display.
func (p *Pacer) SetRefreshRate(hz int) {
	if hz < 24 || hz > 1000 {
		hz = fallbackHz
	}
	interval := time.Second / time.Duration(hz)
	if p.interval != interval {
		p.interval = interval
		p.armed = false
	}
}

// Interval returns the nominal target frame period, not measured scanout time.
func (p *Pacer) Interval() time.Duration { return p.interval }

// Missed returns slots skipped after a late render; unused idle slots are excluded.
func (p *Pacer) Missed() uint64 { return p.missed }

// Wait returns how long to wait for the next frame or an input/publication wake.
// An idle window uses only the caller's fallback timeout. If it has already
// reached the next slot, disarm cadence so the next demand can draw immediately.
func (p *Pacer) Wait(now time.Duration, work bool, fallback time.Duration) time.Duration {
	if !work {
		if p.armed && now >= p.next {
			p.armed = false
		}
		return fallback
	}
	if !p.armed || now >= p.next {
		return 0
	}
	return min(fallback, p.next-now)
}

// Deferred schedules a short retry after a nonblocking GPU acquire, CPU buffer release, or resize
// without recording a presented frame or spinning the event owner.
func (p *Pacer) Deferred(now time.Duration) {
	p.next = now + time.Millisecond
	p.armed = true
}

// Presented records the rendering interval (including scene preparation).
// Short scheduling jitter does not move the grid. Work that overruns one or
// more slots jumps directly to the next available slot. The half-interval
// minimum start separation avoids near-simultaneous frames after late wakes.
func (p *Pacer) Presented(start, finish time.Duration) {
	if finish < start {
		panic("frame finish before start")
	}
	slot := start
	if p.armed {
		slot = p.next
		if start < slot {
			panic("frame presented before deadline")
		}
		skipped := (start - slot) / p.interval
		slot += skipped * p.interval
		p.missed += uint64(skipped)
	}
	next := slot + p.interval
	earliest := max(finish, start+p.interval/2)
	if next < earliest {
		skipped := (earliest - next + p.interval - 1) / p.interval
		next += skipped * p.interval
		p.missed += uint64(skipped)
	}
	p.next = next
	p.armed = true
}

// PollMilliseconds rounds a positive wait up for SDL's integer timeout to
// avoid a busy loop just before a deadline.
func PollMilliseconds(wait time.Duration) int {
	if wait <= 0 {
		return 0
	}
	return int((wait-1)/time.Millisecond) + 1
}
