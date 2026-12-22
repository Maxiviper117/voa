package main

import (
	"testing"
	"time"

	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/ui"
)

func gestureLab() *Lab {
	l := Build(nil)
	l.drag.node.Bounds = ui.Rect{W: 96, H: 48}
	return l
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
	l := gestureLab()
	redraw, quit := l.update(time.Second, events)
	if len(events) != 402 || !redraw || quit || l.gesture.Phase() != behavior.DragIdle || l.drag.x.Value() != 200 || l.drag.x.Velocity() != 500 {
		t.Fatalf("batch size %d, position %v, velocity %v", len(events), l.drag.x.Value(), l.drag.x.Velocity())
	}
	redraw, _ = l.update(4*time.Second, nil)
	if !redraw || l.drag.x.Value() != 280 || l.e.Active() {
		t.Fatal("settled pose was not presented")
	}
	if redraw, _ := l.update(5*time.Second, nil); redraw {
		t.Fatal("idle frame requested a redraw")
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
			l := gestureLab()
			// Cross the SDL tick rollover. All samples arrive in a single frame.
			start := ^uint32(0) - 50
			l.update(time.Second, []pointerSample{
				{2, 10, 10, start}, {3, 30, 10, start + 70}, {3, 35, 10, start + 70},
				{3, 105, 10, start + 140}, {4, 120, 10, start + 150 + tc.hold},
			})
			if l.drag.x.Value() != 110 {
				t.Fatal("lost final release position")
			}
			l.update(4*time.Second, nil)
			if l.drag.x.Value() != tc.want {
				t.Fatalf("snap = %v, want %v", l.drag.x.Value(), tc.want)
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
	l := gestureLab()
	l.update(time.Second, b.read(poll, true))
	if count != len(b) || l.gesture.Phase() != behavior.DragMoving {
		t.Fatal("drain did not stop at the frame budget")
	}
	_, quit := l.update(2*time.Second, b.read(poll, true))
	if !quit || count != len(b)+2 || l.gesture.Phase() != behavior.DragIdle {
		t.Fatal("release and quit must be processed in order")
	}
}
