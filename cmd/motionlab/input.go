package main

import (
	"slices"
	"time"

	"github.com/Maxiviper117/voa/motion"
	"github.com/Maxiviper117/voa/ui"
	"github.com/Maxiviper117/voa/unified"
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

type lab struct {
	*unified.Renderer
	app     *session
	pending int
}

func (l *lab) target(s pointerSample) targetedSample {
	t := targetedSample{pointerSample: s}
	if s.kind == 2 || s.kind == 4 {
		t.target, _ = l.Displayed.Event(ui.NativeInput{Kind: 2, X: s.x, Y: s.y})
		if t.target.Kind == dragKey {
			// Use the last displayed position, even if the spring is now farther along.
			x, _, _ := l.Displayed.Point(0, dragKey)
			b := l.Window.Metrics().LogicalRect(l.Tree.Nodes[dragKey].Bounds)
			t.offset = x - b.X - b.W/2
		}
	}
	return t
}

func (l *lab) apply(c changes) (bool, error) {
	if c.err != nil {
		return false, c.err
	}
	if c.layout {
		s, ok, err := l.app.mail.After(l.Current.Revision)
		if err != nil {
			return false, err
		}
		if ok {
			if err := l.Apply(s); err != nil {
				return false, err
			}
			// Layout follows the reordered children. Keep paint and hit order
			// stable by layer key while the three cards cross one another.
			slices.Sort(l.Tree.Rows)
		}
	}
	if l.Tree.Nodes[dragKey] == nil {
		if c.study != "" {
			l.playStudy(c.study)
		}
		return c.layout || c.study != "", nil
	}
	if c.retarget {
		x := l.Layer(springKey).X
		goal := 0.
		if c.springRight {
			goal = 280
		}
		x.To(goal, motion.DefaultSpring)
	}
	if c.play {
		for i := 0; i < 3; i++ {
			layer := l.Layer(staggerKey(i))
			layer.Y.Set(16)
			layer.Opacity.Set(.12)
			layer.Scale.Set(.82)
			delay := time.Duration(i) * 90 * time.Millisecond
			spr := motion.DefaultSpring
			layer.Y.Timeline(motion.Cue{After: delay, Target: 0, Spring: &spr})
			layer.Scale.Timeline(motion.Cue{After: delay, Target: 1, Spring: &spr})
			layer.Opacity.Timeline(motion.Cue{After: delay, Target: 1, Duration: 300 * time.Millisecond, Ease: motion.EaseOut})
		}
	}
	x := l.Layer(dragKey).X
	if c.reset {
		x.To(0, motion.DefaultSpring)
	}
	if u := c.drag; u.changed {
		x.Drag(u.x, u.velocity)
		if u.released {
			x.To(u.goal, motion.DefaultSpring)
		}
	}
	return c.layout || c.retarget || c.play || c.reset || c.drag.changed, nil
}

// Capture uses the same input and render paths, with a barrier at each scripted action.
func (l *lab) inject(kind int, x, y float64) error {
	var err error
	nativeErr := l.Window.InjectPointer(kind, x, y, func(k int, px, py float64) {
		s := pointerSample{k, px, py, uint32(l.Engine.Now.Milliseconds())}
		l.app.input <- []targetedSample{l.target(s)}
		_, err = l.apply(<-l.app.replies)
	})
	if nativeErr != nil {
		return nativeErr
	}
	return err
}

// Bound the time spent waiting for the app, including when it is stalled.
// Each input batch produces exactly one reply. Leave excess input in SDL.
func (l *lab) update(at time.Duration, events []pointerSample) (redraw, quit bool, err error) {
	redraw = l.Engine.Active()
	l.Advance(at)
	var input []targetedSample
	for _, ev := range events {
		switch ev.kind {
		case 1:
			return false, true, nil
		case 5:
			redraw = true
		case 2, 3, 4:
			if input == nil {
				input = make([]targetedSample, 0, len(events))
			}
			input = append(input, l.target(ev))
		}
	}
	if len(input) > 0 {
		l.app.input <- input
		l.pending++
	}
	if l.pending == 0 {
		return redraw, false, nil
	}
	// A fast reply can still affect this frame. Never wait a full frame for it.
	deadline := time.NewTimer(time.Millisecond)
	defer deadline.Stop()
	for l.pending > 0 {
		select {
		case change := <-l.app.replies:
			l.pending--
			changed, e := l.apply(change)
			if e != nil {
				return false, false, e
			}
			redraw = redraw || changed
		case <-deadline.C:
			return redraw, false, nil
		}
	}
	return redraw, false, nil
}

func (l *lab) run() error {
	start := time.Now()
	var batch pointerBatch
	var next time.Time
	interval := frameInterval(l.Window.RefreshRate())
	for {
		time.Sleep(time.Until(next))
		var events []pointerSample
		if l.pending < cap(l.app.input) {
			events = batch.read(l.Window.TimedPointerEvent, l.Engine.Active() || l.pending > 0 || l.Window.NeedsRedraw())
		}
		frame := time.Now()
		redraw, quit, err := l.update(frame.Sub(start), events)
		if err != nil || quit {
			return err
		}
		if !redraw && !l.Window.NeedsRedraw() {
			continue
		}
		for _, ev := range events {
			if ev.kind == 5 {
				interval = frameInterval(l.Window.RefreshRate())
				break
			}
		}
		if _, err = l.Present(""); err != nil {
			return err
		}
		next = frame.Add(interval)
	}
}

func frameInterval(hz int) time.Duration {
	if hz <= 0 {
		hz = 120
	}
	return time.Second / time.Duration(hz)
}
