package main

import (
	"time"

	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/motion"
)

type pointerSample struct {
	kind  int
	x, y  float64
	ticks uint32
}

// Bound each drain so a continuous stream cannot starve presentation.
// Excess input stays queued. Never discard a press or release.
type pointerBatch [512]pointerSample

func (b *pointerBatch) read(poll func(int) (int, float64, float64, uint32), active bool) []pointerSample {
	timeout := 0
	if !active {
		timeout = -1
	}
	for i := range b {
		kind, x, y, ticks := poll(timeout)
		if kind == 0 {
			return b[:i]
		}
		b[i] = pointerSample{kind, x, y, ticks}
		if kind == 1 {
			return b[:i+1]
		}
		timeout = 0
	}
	return b[:]
}

func (l *Lab) update(at time.Duration, events []pointerSample) (redraw, quit bool) {
	// Present the last frame even when advancing settles every track.
	redraw = l.e.Active()
	l.e.AdvanceTo(at)
	for _, ev := range events {
		if ev.kind == 1 {
			return false, true
		}
		if l.pointer(ev) {
			redraw = true
		}
	}
	return redraw, false
}

func (l *Lab) pointer(ev pointerSample) bool {
	point := behavior.Point{X: ev.x, Y: ev.y}
	switch ev.kind {
	case 2:
		d := l.drag.node.Bounds
		d.X += l.drag.x.Value()
		if ev.x < d.X || ev.x >= d.X+d.W || ev.y < d.Y || ev.y >= d.Y+d.H {
			return false
		}
		if _, ok := l.gesture.Press(0, point); !ok {
			return false
		}
		l.pressTime = ev.ticks
		l.originOffset = l.drag.x.Value()
		l.velocity.Reset()
		l.velocity.Add(0, point)
		l.drag.x.Drag(l.originOffset, 0)
	case 3, 4:
		var move behavior.DragEvent
		var ok bool
		if ev.kind == 4 {
			move, ok = l.gesture.End(0, point)
			if !ok {
				return l.root.Click(ev.x, ev.y)
			}
		} else {
			move, ok = l.gesture.Move(0, point)
			if !ok {
				return false
			}
		}
		// Keep every sample for velocity, but present only the final pose.
		elapsed := time.Duration(ev.ticks-l.pressTime) * time.Millisecond
		l.velocity.Add(elapsed, point)
		v := behavior.Clamp(l.velocity.Velocity(elapsed).X, -1500, 1500)
		x := behavior.Clamp(l.originOffset+move.Total.X, 0, 280)
		l.drag.x.Drag(x, v)
		if move.Ended {
			goal := 0.
			if x+v*.07 > 140 {
				goal = 280
			}
			l.drag.x.To(goal, motion.DefaultSpring)
		}
	case 5:
		// Window events can require repainting an otherwise idle scene.
	default:
		return false
	}
	return true
}
