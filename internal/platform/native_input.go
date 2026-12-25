//go:build linux || (windows && amd64)

package platform

/*
#include "native.h"
*/
import "C"
import (
	"fmt"
	"time"
	"unsafe"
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
	var cx, cy C.int
	var stamp C.uint32_t
	kind = int(C.wait_pointer(&cx, &cy, &stamp, C.int(timeout)))
	x, y = n.inputMetrics().NativeToLogical(float64(cx), float64(cy))
	return kind, x, y, uint32(stamp)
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
	x, y = n.inputMetrics().LogicalToNative(x, y)
	if C.push_pointer(n.w, C.int(kind), C.int(x), C.int(y)) != 1 {
		return sdlError("pointer queue")
	}
	return nil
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
			C.SDL_SetWindowSize(w.w, C.int(nw), C.int(nh))
			C.SDL_PumpEvents()
		}
		w.metricsDirty = true
		m, ok := w.queryMetrics()
		if !ok {
			return fmt.Errorf("drawable size unavailable")
		}
		return a.rebuildMetrics(false, m)
	}
	accelerated := w.accelerated
	logicalInput := w.logicalInput
	own := a.OwnCPU()
	workers := a.blend.workers()
	tiled, verify := a.blend.tiled(), a.blend.verifyTiles()
	// Ask SDL for the new native size before retiring this drawable.
	nw, nh := w.Metrics().NativeSizeForLogical(width, height)
	C.SDL_SetWindowSize(w.w, C.int(nw), C.int(nh))
	C.SDL_PumpEvents()
	a.Close()
	w.Close()
	fresh, err := OpenBackend("Voa - Unified scene", width, height, accelerated)
	if err != nil {
		return err
	}
	*w = *fresh
	w.logicalInput = logicalInput
	var rw, rh C.int
	if C.voa_GetRendererOutputSize(w.r, &rw, &rh) != 0 || int(rw) != w.Width || int(rh) != w.Height {
		return fmt.Errorf("new drawable size mismatch %dx%d", rw, rh)
	}
	next, err := NewAtlasRenderer(w)
	if err != nil {
		return err
	}
	if own {
		if err := next.UseOwnCPU(); err != nil {
			next.Close()
			return err
		}
	}
	if workers != 0 {
		var err error
		if tiled {
			err = next.UseTiledBlend2D(workers, verify)
		} else {
			err = next.UseBlend2D(workers)
		}
		if err != nil {
			next.Close()
			return err
		}
	}
	*a = *next
	return nil
}

// NativeInput carries an event from the native loop to the renderer for targeting.
type NativeInput struct {
	Kind int
	X, Y float64
	Key  int
	Text string
}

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
	defer n.armLivePump()()
	var x, y C.double
	var key C.int
	var text [32]C.char
	var wake C.uint32_t
	if n.frameWake != nil {
		wake = n.frameWake.kind
	}
	kind := C.wait_board_wake(&x, &y, &key, &text[0], C.int(timeout), wake)
	if kind == 9 {
		n.frameWake.queued.Store(false)
		kind = 3
	}
	lx, ly := n.inputMetrics().NativeToLogical(float64(x), float64(y))
	return NativeInput{int(kind), lx, ly, int(key), C.GoString(&text[0])}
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
	var rc C.int
	switch input.Kind {
	case 2:
		x, y := n.inputMetrics().LogicalToNative(input.X, input.Y)
		rc = C.push_click(n.w, C.int(x), C.int(y))
	case 4:
		s := C.CString(input.Text)
		defer C.free(unsafe.Pointer(s))
		rc = C.push_text(n.w, s)
	case 5:
		rc = C.push_key(n.w, C.int(input.Key))
	default:
		return NativeInput{}, fmt.Errorf("unknown input")
	}
	if rc != 1 {
		return NativeInput{}, sdlError("inject")
	}
	for until := time.Now().Add(time.Second); time.Now().Before(until); {
		e := n.PollInput(50)
		if e.Kind == input.Kind {
			return e, nil
		}
	}
	return NativeInput{}, fmt.Errorf("input timed out")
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

func (n *Window) pollControl(timeout int, latest C.int) ControlInput {
	if n.host != nil {
		return n.pollHost(timeout, latest != 0)
	}
	defer n.armLivePump()()
	var x, y, wheel C.double
	var key, mod, repeat C.int
	var txt [32]C.char
	var wake C.uint32_t
	if n.frameWake != nil {
		wake = n.frameWake.kind
	}
	if len(n.clipboardResults) > 0 {
		timeout = 0
	}
	k := int(C.wait_control_wake(&x, &y, &wheel, &key, &mod, &repeat, &txt[0], C.int(timeout), wake, latest))
	if k == 9 {
		n.frameWake.queued.Store(false)
		k = 3
	}
	if k == 0 && len(n.clipboardResults) > 0 {
		e := n.clipboardResults[0]
		n.clipboardResults[0] = ControlInput{}
		n.clipboardResults = n.clipboardResults[1:]
		return e
	}
	lx, ly := n.inputMetrics().NativeToLogical(float64(x), float64(y))
	return ControlInput{Kind: k, X: lx, Y: ly, ScrollY: float64(wheel), Key: int(key), Shift: int(mod)&3 != 0, Ctrl: int(mod)&0xc0 != 0 && int(mod)&0x300 == 0, Repeat: repeat != 0, Text: C.GoString(&txt[0])}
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
	var rc C.int
	x, y := n.inputMetrics().LogicalToNative(e.X, e.Y)
	switch e.Kind {
	case 2:
		rc = C.push_click(n.w, C.int(x), C.int(y))
	case 4:
		t := C.CString(e.Text)
		defer C.free(unsafe.Pointer(t))
		rc = C.push_text(n.w, t)
	case 5:
		mod, rep := 0, 0
		if e.Shift {
			mod = 1
		}
		if e.Ctrl {
			mod |= 0x40
		}
		if e.Repeat {
			rep = 1
		}
		rc = C.push_control_key(n.w, C.int(e.Key), C.int(mod), C.int(rep))
	case 6:
		rc = C.push_pointer(n.w, 3, C.int(x), C.int(y))
	case 7:
		rc = C.push_pointer(n.w, 2, C.int(x), C.int(y))
	case 10:
		rc = C.push_control_wheel(n.w, C.double(x), C.double(y), C.double(e.ScrollY))
	default:
		return ControlInput{}, fmt.Errorf("unsupported synthetic event")
	}
	if rc != 1 {
		return ControlInput{}, sdlError("inject control")
	}
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); {
		v := n.PollControl(50)
		if v.Kind == e.Kind {
			return v, nil
		}
	}
	return ControlInput{}, fmt.Errorf("control event timeout")
}

// QueuePointerFixture leaves a press (2), move (3) or release (4) for the native event pump.
func QueuePointerFixture(w *Window, kind int, x, y float64) error { return w.queuePointer(kind, x, y) }

var nativeClockStart = time.Now()
