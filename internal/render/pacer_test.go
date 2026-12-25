package render

import (
	"testing"
	"time"
)

func TestPacerAbsoluteCadenceAndRecovery(t *testing.T) {
	p := NewPacer(100)
	ms := time.Millisecond
	fallback := 64 * ms
	check := func(now time.Duration, work bool, want time.Duration) {
		t.Helper()
		if got := p.Wait(now, work, fallback); got != want {
			t.Fatalf("time %s, work=%v: wait %s want %s", now, work, got, want)
		}
	}
	check(0, false, fallback)
	check(0, true, 0)
	p.Presented(0, 2*ms)
	check(2*ms, true, 8*ms)
	check(10*ms, true, 0)
	// Jitter in the actual start time doesn't move the target grid.
	p.Presented(11*ms, 13*ms)
	check(13*ms, true, 7*ms)
	check(20*ms, true, 0)
	// Finishing after three expired slots jumps directly to the next one.
	p.Presented(20*ms, 57*ms)
	check(57*ms, true, 3*ms)
	if p.Missed() != 3 {
		t.Fatal(p.Missed())
	}
	check(60*ms, true, 0)
	p.Presented(60*ms, 61*ms)
	check(80*ms, false, fallback)
	// No idle slots counted as dropped frames; first new demand immediate.
	check(300*ms, true, 0)
	p.Presented(300*ms, 301*ms)
	check(301*ms, true, 9*ms)
	if p.Missed() != 3 {
		t.Fatal(p.Missed())
	}
	// Change monitor frequency; resume with the new nominal interval.
	p.SetRefreshRate(50)
	check(302*ms, true, 0)
	p.Presented(302*ms, 303*ms)
	check(303*ms, true, 19*ms)
}

func TestPacerNoLateWakeBurst(t *testing.T) {
	p := NewPacer(100)
	p.Presented(0, time.Millisecond)
	p.Presented(19*time.Millisecond, 19*time.Millisecond)
	if got := p.Wait(19*time.Millisecond, true, time.Second); got != 11*time.Millisecond {
		t.Fatalf("late wake should not create near-adjacent starts, wait %v", got)
	}
	if p.Missed() != 1 {
		t.Fatal(p.Missed())
	}
	fallback := NewPacer(0)
	if fallback.Interval() != time.Second/60 {
		t.Fatal("unknown monitor refresh fallback")
	}
	for _, tt := range []struct {
		d time.Duration
		n int
	}{{0, 0}, {1, 1}, {time.Millisecond, 1}, {time.Millisecond + 1, 2}} {
		if got := PollMilliseconds(tt.d); got != tt.n {
			t.Fatal(tt, got)
		}
	}
}

// The event trace has 500 ordered updates and alternating 2ms/35ms render
// costs. An uncapped loop draws as soon as it can; the paced loop draws the
// newest committed revision at its next slot, including the final revision.
func simulatePacing(paced bool) (frames int, missed uint64, minGap, maxGap, finalLatency time.Duration) {
	type sample struct {
		start, finish time.Duration
		revision      int
	}
	const total = 500
	var samples []sample
	var p = NewPacer(100)
	var now time.Duration
	for now < total*time.Millisecond || len(samples) == 0 || samples[len(samples)-1].revision < total {
		rev := min(total, int(now/time.Millisecond)+1)
		if len(samples) > 0 && samples[len(samples)-1].revision == rev {
			now = time.Duration(rev) * time.Millisecond
			continue
		}
		if paced {
			if wait := p.Wait(now, true, time.Second); wait > 0 {
				now += wait
				continue
			}
		}
		cost := 2 * time.Millisecond
		if len(samples)%4 == 3 {
			cost = 35 * time.Millisecond
		}
		samples = append(samples, sample{now, now + cost, rev})
		if paced {
			p.Presented(now, now+cost)
		}
		now += cost
	}
	minGap = time.Second
	for i := 1; i < len(samples); i++ {
		gap := samples[i].start - samples[i-1].start
		minGap = min(minGap, gap)
		maxGap = max(maxGap, gap)
	}
	return len(samples), p.Missed(), minGap, maxGap, samples[len(samples)-1].finish - (total-1)*time.Millisecond
}

func TestPacerOverloadTrace(t *testing.T) {
	oldFrames, _, oldMin, oldMax, oldLatency := simulatePacing(false)
	frames, missed, minGap, maxGap, latency := simulatePacing(true)
	t.Logf("fake clock 500 publications, alternating 2ms and 35ms render costs: uncapped draws=%d starts min/max=%v/%v final latency=%v; paced draws=%d missed slots=%d starts min/max=%v/%v final latency=%v", oldFrames, oldMin, oldMax, oldLatency, frames, missed, minGap, maxGap, latency)
	if frames >= oldFrames || minGap < 10*time.Millisecond || maxGap > 40*time.Millisecond || missed == 0 || latency > 75*time.Millisecond {
		t.Fatal("unexpected pacing behavior")
	}
}

func BenchmarkPacerOverloadTrace(b *testing.B) {
	for b.Loop() {
		simulatePacing(true)
	}
}

func BenchmarkPacerDeadline(b *testing.B) {
	p := NewPacer(60)
	var now time.Duration
	b.ReportAllocs()
	for b.Loop() {
		now += p.Wait(now, true, time.Second)
		p.Presented(now, now+time.Millisecond)
		now += time.Millisecond
	}
}

func TestPacerDeferredDoesNotSpin(t *testing.T) {
	p := NewPacer(60)
	p.Deferred(0)
	if w := p.Wait(0, true, time.Second); w != time.Millisecond {
		t.Fatal(w)
	}
	if w := p.Wait(time.Millisecond, true, time.Second); w != 0 {
		t.Fatal(w)
	}
	p.Presented(time.Millisecond, 2*time.Millisecond)
	if p.Missed() != 0 {
		t.Fatal(p.Missed())
	}
}
