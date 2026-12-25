//go:build linux || (windows && amd64)

package platform

/*
#cgo windows LDFLAGS: -limm32
#cgo linux LDFLAGS: -lxcb-imdkit
#include "window_host.h"
*/
import "C"
import (
	"github.com/Maxiviper117/voa/internal/scene"
	"math"
	"unsafe"
)

// SetIMEFocus presents the editor's native caret to the input method owner.
func (w *Window) SetIMEFocus(f scene.IMEFocus) bool {
	if w.host == nil {
		return true
	}
	m := w.Metrics()
	if f.Generation != 0 {
		x, y := m.LogicalToNative(f.Caret.X, f.Caret.Y)
		width, height := m.LogicalToNative(f.Caret.W, f.Caret.H)
		f.Caret = scene.Rect{X: x, Y: y, W: width, H: height}
	}
	return w.host.imeFocus(f)
}
func (h *nativeWindowHost) imeFocus(f scene.IMEFocus) bool {
	b := f.Caret
	return C.voa_host_ime_focus(h.handle, C.uint64_t(f.Session), C.uint64_t(f.Generation), C.int(math.Floor(b.X)), C.int(math.Floor(b.Y)), C.int(max(1, math.Ceil(b.W))), C.int(max(1, math.Ceil(b.H)))) != 0
}

// ResumeIMEInput admits the next native IME key only after the app receipt
// and presented scene have caught up with previous ordered input.
func (w *Window) ResumeIMEInput() {
	if w.host != nil {
		w.host.imeReady()
	}
}
func (h *nativeWindowHost) imeReady() { C.voa_host_ime_ready(h.handle) }
func (h *nativeWindowHost) imeFixture(op int, value string) bool {
	return C.voa_host_ime_fixture(h.handle, C.int(op), (*C.char)(unsafe.Pointer(unsafe.StringData(value))), C.size_t(len(value))) != 0
}

// IMECaret returns the same shaped insertion geometry used to paint the editor.
func (a *AtlasRenderer) IMECaret(n *Node) Rect {
	b, s := n.Bounds, n.Style
	f := a.w.Metrics().Scale
	display := n.TextPresentation()
	run, err := a.shape(fontKeyFor(s), display.Text)
	if err != nil {
		return Rect{}
	}
	cx := min(b.X+b.W-3*f, b.X+s.PX+a.glyphCaretX(fontKeyFor(s), display.Text, run, display.CandidateCaret)+f)
	return Rect{X: cx, Y: b.Y + 9*f, W: 1.5 * f, H: max(0, b.H-18*f)}
}
