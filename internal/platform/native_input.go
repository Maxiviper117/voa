//go:build !android && (linux || (windows && amd64))

package platform

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/nativehost"
	"time"
)

// PointerEvent waits for a pointer event and returns its kind and coordinates.
func (n *Window) PointerEvent(timeout int) (kind int, x, y float64) {
	kind, x, y, _ = n.TimedPointerEvent(timeout)
	return
}

// TimedPointerEvent also returns the SDL queue timestamp in milliseconds.
// Subtract timestamps as uint32 before converting to a duration to handle wraparound.
func (n *Window) TimedPointerEvent(timeout int) (kind int, x, y float64, ticks uint32) {
	if n.host != nil {
		e := n.pollHost(timeout, false)
		if e.PointerType != 0 && !e.Primary {
			return 5, 0, 0, uint32(time.Since(nativeClockStart).Milliseconds())
		}
		switch e.Kind {
		case 7:
			kind = 2
		case 6:
			kind = 3
		case 2:
			kind = 4
		case 1:
			kind = 1
		case 0:
			kind = 0
		default:
			kind = 5
		}
		return kind, e.X, e.Y, uint32(time.Since(nativeClockStart).Milliseconds())
	}
	return n.timedLegacyPointer(timeout)
}

func (n *Window) queuePointer(kind int, x, y float64) error {
	if n.host != nil {
		k := 0
		switch kind {
		case 2:
			k = 7
		case 3:
			k = 6
		case 4:
			k = 2
		}
		if k == 0 || !n.queueHost(ControlInput{Kind: k, X: x, Y: y}) {
			return fmt.Errorf("native pointer queue failed")
		}
		return nil
	}
	return n.queueLegacyPointer(kind, x, y)
}

// InjectPointer passes a synthetic pointer event through SDL to the supplied handler.
func (n *Window) InjectPointer(kind int, x, y float64, handle func(int, float64, float64)) error {
	if err := n.queuePointer(kind, x, y); err != nil {
		return err
	}
	m := n.inputMetrics()
	nx, ny := m.LogicalToNative(x, y)
	targetX, targetY := m.NativeToLogical(float64(int(nx)), float64(int(ny)))
	for until := time.Now().Add(time.Second); time.Now().Before(until); {
		event, px, py := n.PointerEvent(50)
		// A real mouse move may already be ahead of the scripted sample.
		if event == kind && px == targetX && py == targetY {
			handle(event, px, py)
			return nil
		}
	}
	return fmt.Errorf("pointer event timed out")
}

// RecreateDrawable resizes the native window and verifies its drawable dimensions.
// The glyph atlas is a separate texture and remains owned by AtlasRenderer.
// RecreateDrawable fixes a headless OpenGL resize path where SDL reports the new
// size but pixel readback still contains the old EGL surface. Rebuild renderer
// and atlas together; preserve the owning Window and AtlasRenderer pointers.
func (a *AtlasRenderer) RecreateDrawable(width, height int) error {
	if width < 320 || height < 240 {
		return fmt.Errorf("invalid size")
	}
	w := a.w
	if w.state != nil {
		if w.state.failed != nil {
			return w.state.failed
		}
		nw, nh := w.Metrics().NativeSizeForLogical(width, height)
		if w.host != nil {
			if !w.host.resize(nw, nh) {
				return fmt.Errorf("native host resize failed")
			}
			if err := w.host.pump(); err != nil {
				return err
			}
		} else {
			w.resizeLegacyWindow(nw, nh)
		}
		w.metricsDirty = true
		m, ok := w.queryMetrics()
		if !ok {
			return fmt.Errorf("drawable size unavailable")
		}
		return a.rebuildMetrics(false, m)
	}
	return a.recreateLegacyDrawable(width, height)
}

// NativeInput is the portable native event contract.
type NativeInput = nativehost.NativeInput

// PollInput waits up to the specified timeout for native input.
func (n *Window) PollInput(timeout int) NativeInput {
	if n.host != nil {
		e := n.pollHost(timeout, false)
		k := e.Kind
		if e.PointerType != 0 && !e.Primary {
			k = 3
		}
		if k > 5 {
			k = 3
		}
		return NativeInput{Kind: k, X: e.X, Y: e.Y, Key: e.Key, Text: e.Text}
	}
	return n.pollLegacyInput(timeout)
}

// InjectInput sends an event through SDL and returns the decoded native input.
func (n *Window) InjectInput(input NativeInput) (NativeInput, error) {
	if n.host != nil {
		if !n.queueHost(ControlInput{Kind: input.Kind, X: input.X, Y: input.Y, Key: input.Key, Text: input.Text}) {
			return NativeInput{}, fmt.Errorf("native injection failed")
		}
		for until := time.Now().Add(time.Second); time.Now().Before(until); {
			e := n.PollInput(50)
			if e.Kind == input.Kind {
				return e, nil
			}
		}
		return NativeInput{}, fmt.Errorf("native input timed out")
	}
	return n.injectLegacyInput(input)
}

// PollControl waits for input in the form consumed by control dispatch.
func (n *Window) PollControl(timeout int) ControlInput {
	return n.pollControl(timeout, 0)
}

// PollLatestControl samples queued absolute motion for the app's frame-paced
// controls. Raw pointer consumers and exact fixture round trips keep every event.
func (n *Window) PollLatestControl(timeout int) ControlInput {
	return n.pollControl(timeout, 1)
}

func (n *Window) pollControl(timeout int, latest int) ControlInput {
	if n.host != nil {
		return n.pollHost(timeout, latest != 0)
	}
	return n.pollLegacyControl(timeout, latest)
}

// InjectControl round-trips control input through the native event queue.
func (n *Window) InjectControl(e ControlInput) (ControlInput, error) {
	if n.host != nil {
		if !n.queueHost(e) {
			return ControlInput{}, fmt.Errorf("native injection failed")
		}
		for until := time.Now().Add(time.Second); time.Now().Before(until); {
			v := n.PollControl(50)
			if v.Kind == e.Kind {
				return v, nil
			}
		}
		return ControlInput{}, fmt.Errorf("native input timed out")
	}
	return n.injectLegacyControl(e)
}

// QueuePointerFixture leaves a press (2), move (3) or release (4) for the native event pump.
func QueuePointerFixture(w *Window, kind int, x, y float64) error { return w.queuePointer(kind, x, y) }

var nativeClockStart = time.Now()
