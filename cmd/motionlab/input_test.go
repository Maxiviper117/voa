package main

import (
	"testing"

	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/unified"
)

func dragSamples(samples []pointerSample) []targetedSample {
	out := make([]targetedSample, len(samples))
	for i, s := range samples {
		out[i].pointerSample = s
		if s.kind == 2 {
			out[i].target = unified.Event{Kind: dragKey, Revision: 1}
		}
	}
	return out
}

func TestQueuedGesture(t *testing.T) {
	var batch pointerBatch
	input := []pointerSample{{2, 10, 10, 0}}
	for i := 1; i <= 400; i++ {
		input = append(input, pointerSample{3, 10 + float64(i)/2, 10, uint32(i)})
	}
	input = append(input, pointerSample{4, 210, 10, 400})
	calls := 0
	events := batch.read(func(timeout int) (int, float64, float64, uint32) {
		if (calls == 0 && timeout != -1) || (calls > 0 && timeout != 0) {
			t.Fatalf("poll %d timeout %d", calls, timeout)
		}
		calls++
		if len(input) == 0 {
			return 0, 0, 0, 0
		}
		e := input[0]
		input = input[1:]
		return e.kind, e.x, e.y, e.ticks
	}, false)
	s := startApp(newApp)
	defer s.close()
	if init := <-s.replies; init.err != nil {
		t.Fatal(init.err)
	}
	s.input <- dragSamples(events)
	u := (<-s.replies).drag
	if len(events) != 402 || !u.released || u.x != 200 || u.velocity != 500 || u.goal != 280 {
		t.Fatalf("batch size %d, result %+v", len(events), u)
	}
	if _, published, err := s.mail.After(1); err != nil || published {
		t.Fatal("drag republished scene geometry")
	}
}

func TestReleaseUsesSampleTime(t *testing.T) {
	for _, tc := range []struct {
		name string
		hold uint32
		want float64
	}{
		{"flick", 0, 280}, {"stationary hold", 150, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newGesture()
			// Cross the SDL tick rollover. All samples arrive in a single frame.
			start := ^uint32(0) - 50
			events := dragSamples([]pointerSample{
				{2, 10, 10, start}, {3, 30, 10, start + 70}, {3, 35, 10, start + 70},
				{3, 105, 10, start + 140}, {4, 120, 10, start + 150 + tc.hold},
			})
			var u dragUpdate
			for _, ev := range events {
				u, _ = g.handle(ev)
			}
			if !u.released || u.x != 110 {
				t.Fatal("lost final release position")
			}
			if u.goal != tc.want {
				t.Fatalf("snap = %v, want %v", u.goal, tc.want)
			}
		})
	}
}

func TestBatchBoundAndQuit(t *testing.T) {
	var b pointerBatch
	count := 0
	poll := func(timeout int) (int, float64, float64, uint32) {
		if timeout != 0 {
			t.Fatal("animation blocked on input")
		}
		count++
		if count == len(b)+1 {
			return 4, 30, 10, 20
		}
		if count > len(b)+1 {
			return 1, 0, 0, 0
		}
		if count == 1 {
			return 2, 10, 10, 0
		}
		return 3, 20, 10, 10
	}
	g := newGesture()
	for _, ev := range dragSamples(b.read(poll, true)) {
		g.handle(ev)
	}
	if count != len(b) || g.drag.Phase() != behavior.DragMoving {
		t.Fatal("drain did not stop at the frame budget")
	}
	tail := b.read(poll, true)
	if len(tail) != 2 || tail[0].kind != 4 || tail[1].kind != 1 {
		t.Fatalf("release and quit out of order: %v", tail)
	}
	g.handle(targetedSample{pointerSample: tail[0]})
	if g.drag.Phase() != behavior.DragIdle {
		t.Fatal("lost release")
	}
}
