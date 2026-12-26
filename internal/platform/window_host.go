//go:build !android && (linux || (windows && amd64))

package platform

/*
#cgo linux LDFLAGS: -lxcb-randr -lxcb-xinput -lxcb-xkb -lxkbcommon-x11 -lxkbcommon -pthread
#include <stdlib.h>
#include "window_host.h"
*/
import "C"

import (
	"fmt"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/Maxiviper117/voa/internal/platform/vulkan"
	"github.com/Maxiviper117/voa/internal/scene"
)

// windowHost is the native CPU host boundary. It owns event delivery and
// window lifetime, independently of framebuffer transport and UI state.
// Only wake may be called from another thread, through FrameWake.
type windowHost interface {
	name() string
	metrics() (DisplayMetrics, bool)
	refresh() int
	resize(int, int) bool
	pump() error
	poll(int, bool) (ControlInput, error)
	changed(bool) bool
	closing() bool
	suspended() bool
	setLive(uintptr)
	arm(bool)
	expose() bool
	wake() bool
	setCursor(Cursor) bool
	clipboard(scene.ClipboardRequest) bool
	dropZones([]scene.DropZone) bool
	dropAck(uint64, bool) bool
	imeFocus(scene.IMEFocus) bool
	imeReady()
	inject(ControlInput) bool
	close()
}

type nativeWindowHost struct{ handle *C.VoaHost }

func openNativeHost(title string, width, height int) *nativeWindowHost {
	if width < 1 || height < 1 || width > 16384 || height > 16384 {
		return nil
	}
	name := C.CString(title)
	defer C.free(unsafe.Pointer(name))
	h := C.voa_host_open(name, C.int(width), C.int(height))
	if h == nil {
		return nil
	}
	return &nativeWindowHost{h}
}
func (h *nativeWindowHost) gpuSurface() (vulkan.Surface, bool) {
	var connection, window C.uintptr_t
	ok := C.voa_host_gpu_handles(h.handle, &connection, &window) != 0
	return vulkan.Surface{Connection: uintptr(connection), Window: uintptr(window)}, ok
}
func (h *nativeWindowHost) name() string { return C.GoString(C.voa_host_name(h.handle)) }
func (h *nativeWindowHost) metrics() (DisplayMetrics, bool) {
	var w, height C.int
	var scale C.double
	if C.voa_host_metrics(h.handle, &w, &height, &scale) == 0 {
		return DisplayMetrics{}, false
	}
	return NewDisplayMetrics(int(w), int(height), int(w), int(height), float64(scale)), true
}
func (h *nativeWindowHost) refresh() int { return int(C.voa_host_refresh(h.handle)) }
func (h *nativeWindowHost) resize(w, height int) bool {
	return C.voa_host_resize(h.handle, C.int(w), C.int(height)) != 0
}
func (h *nativeWindowHost) pump() error {
	if C.voa_host_pump(h.handle) == 0 {
		return fmt.Errorf("%s event pump failed (connection or input capacity)", h.name())
	}
	return nil
}
func (h *nativeWindowHost) poll(timeout int, latest bool) (ControlInput, error) {
	var e C.VoaHostInput
	k := int(C.voa_host_poll(h.handle, C.int(max(0, timeout)), boolInt(latest), &e))
	if k < 0 {
		return ControlInput{}, fmt.Errorf("%s event wait failed", h.name())
	}
	text := C.GoString(&e.text[0])
	if e.payload != nil {
		text = C.GoStringN(e.payload, C.int(e.payload_size))
		C.free(unsafe.Pointer(e.payload))
	}
	if k == scene.IMEUpdateKind {
		u := scene.DecodeIMEUpdate(text, scene.IMEWire{CommitSize: uint32(e.ime_commit_size), DeleteBefore: uint32(e.ime_delete_before), DeleteAfter: uint32(e.ime_delete_after), Begin: int(e.ime_cursor_begin), End: int(e.ime_cursor_end), CommitPresent: e.ime_commit_present != 0, CaretMode: int(e.ime_caret_mode), CaretDelta: int(e.ime_caret_delta), ContextRevision: uint64(e.ime_context_revision), RangeFlags: int(e.ime_range_flags), ReplaceStart: int(e.ime_replace_start), ReplaceEnd: int(e.ime_replace_end), MarkStart: int(e.ime_mark_start), MarkEnd: int(e.ime_mark_end), SelectionCursor: int(e.ime_selection_cursor), SelectionAnchor: int(e.ime_selection_anchor), VisualCursor: int(e.ime_visual_cursor), VisualAnchor: int(e.ime_visual_anchor)})
		return ControlInput{Kind: k, IMEGeneration: uint64(e.ime_generation), IMESerial: uint64(e.ime_serial), IMEUpdate: u}, nil
	}
	if k == scene.ClipboardResultKind && (!utf8.ValidString(text) || strings.ContainsRune(text, 0)) {
		e.clipboard_ok = 0
		text = ""
	}
	if k == scene.IMECommitKind && (!utf8.ValidString(text) || strings.ContainsRune(text, 0)) {
		return ControlInput{Kind: 3}, nil
	}
	if k == scene.DropInputKind {
		if drop, ok := scene.DecodeDrop(uint64(e.drop_id), uint64(e.drop_revision), uint64(e.drop_serial), scene.DropFormat(e.drop_format), e.drop_uri_list != 0, text); ok {
			drop.Expires = time.Now().Add(time.Duration(e.drop_deadline) * time.Millisecond)
			return ControlInput{Kind: k, Drop: &drop}, nil
		}
		h.dropAck(uint64(e.drop_serial), false)
		return ControlInput{Kind: 3}, nil
	}
	return ControlInput{Kind: k, IMEGeneration: uint64(e.ime_generation), IMESerial: uint64(e.ime_serial), ClipboardID: uint64(e.clipboard_id), ClipboardOK: e.clipboard_ok != 0, Ctrl: e.ctrl != 0, PointerID: uint64(e.pointer_id), PointerType: scene.PointerType(e.pointer_type), Primary: e.primary != 0, X: float64(e.x), Y: float64(e.y), ScrollY: float64(e.wheel), Key: int(e.key), Shift: e.shift != 0, Repeat: e.repeat != 0, Text: text}, nil
}
func boolInt(b bool) C.int {
	if b {
		return 1
	}
	return 0
}
func (h *nativeWindowHost) changed(consume bool) bool {
	return C.voa_host_changed(h.handle, boolInt(consume)) != 0
}
func (h *nativeWindowHost) suspended() bool   { return C.voa_host_suspended(h.handle) != 0 }
func (h *nativeWindowHost) closing() bool     { return C.voa_host_closing(h.handle) != 0 }
func (h *nativeWindowHost) setLive(v uintptr) { C.voa_host_live(h.handle, C.uintptr_t(v)) }
func (h *nativeWindowHost) arm(v bool)        { C.voa_host_arm(h.handle, boolInt(v)) }
func (h *nativeWindowHost) expose() bool      { return C.voa_host_expose(h.handle) != 0 }
func (h *nativeWindowHost) wake() bool        { return C.voa_host_wake(h.handle) != 0 }
func (h *nativeWindowHost) inject(e ControlInput) bool {
	in := C.VoaHostInput{kind: C.int(e.Kind), ime_generation: C.uint64_t(e.IMEGeneration), ime_serial: C.uint64_t(e.IMESerial), ctrl: boolInt(e.Ctrl), clipboard_id: C.uint64_t(e.ClipboardID), clipboard_ok: boolInt(e.ClipboardOK), pointer_id: C.uint64_t(e.PointerID), pointer_type: C.int(e.PointerType), primary: boolInt(e.Primary), key: C.int(e.Key), shift: boolInt(e.Shift), repeat: boolInt(e.Repeat), x: C.double(e.X), y: C.double(e.Y), wheel: C.double(e.ScrollY)}
	text := e.Text
	if e.Kind == scene.IMEUpdateKind {
		payload, wire, ok := scene.EncodeIMEUpdate(e.IMEUpdate)
		if !ok {
			return false
		}
		text = payload
		in.ime_commit_size = C.uint32_t(wire.CommitSize)
		in.ime_delete_before, in.ime_delete_after = C.uint32_t(wire.DeleteBefore), C.uint32_t(wire.DeleteAfter)
		in.ime_cursor_begin, in.ime_cursor_end = C.int(wire.Begin), C.int(wire.End)
		in.ime_commit_present, in.ime_caret_mode, in.ime_caret_delta = boolInt(wire.CommitPresent), C.int(wire.CaretMode), C.int(wire.CaretDelta)
		in.ime_context_revision, in.ime_range_flags = C.uint64_t(wire.ContextRevision), C.int(wire.RangeFlags)
		in.ime_replace_start, in.ime_replace_end = C.int(wire.ReplaceStart), C.int(wire.ReplaceEnd)
		in.ime_mark_start, in.ime_mark_end = C.int(wire.MarkStart), C.int(wire.MarkEnd)
		in.ime_selection_cursor, in.ime_selection_anchor = C.int(wire.SelectionCursor), C.int(wire.SelectionAnchor)
		in.ime_visual_cursor, in.ime_visual_anchor = C.int(wire.VisualCursor), C.int(wire.VisualAnchor)
	}
	if len(text) >= len(in.text) {
		if len(text) > scene.MaxClipboardBytes {
			return false
		}
		return C.voa_host_inject_text(h.handle, in, (*C.char)(unsafe.Pointer(unsafe.StringData(text))), C.size_t(len(text))) != 0
	}
	for i, c := range []byte(text) {
		in.text[i] = C.char(c)
	}
	return C.voa_host_inject(h.handle, in) != 0
}
func (h *nativeWindowHost) close() {
	C.voa_host_close(h.handle)
	h.handle = nil
}
func (h *nativeWindowHost) cpuSurface() cpuSurface {
	s := C.voa_host_surface(h.handle)
	if s == nil {
		return nil
	}
	return &nativeCPUSurface{handle: s}
}

// HostBackend identifies the owner of the window and event pump separately
// from Backend, which identifies the renderer/presenter.
func (w *Window) HostBackend() string {
	if w.host != nil {
		return w.host.name()
	}
	return "sdl"
}

// EventError reports a native host failure observed by PollInput/PollControl.
// A close request is not a failure.
func (w *Window) EventError() error { return w.hostErr }

func (w *Window) pollHost(timeout int, latest bool) ControlInput {
	defer w.armLivePump()()
	e, err := w.host.poll(timeout, latest)
	if err != nil {
		w.hostErr = err
		return ControlInput{Kind: 1}
	}
	if e.Kind == 9 {
		if w.frameWake != nil {
			w.frameWake.queued.Store(false)
		}
		e.Kind = 3
	}
	e.X, e.Y = w.inputMetrics().NativeToLogical(e.X, e.Y)
	return e
}
func (w *Window) queueHost(e ControlInput) bool {
	e.X, e.Y = w.inputMetrics().LogicalToNative(e.X, e.Y)
	return w.host.inject(e)
}

func openNativeRenderer(title string, width, height int, policy Renderer) (*Window, *AtlasRenderer, error) {
	runtime.LockOSThread()
	h := openNativeHost(title, width, height)
	if h == nil {
		runtime.UnlockOSThread()
		return nil, nil, fmt.Errorf("native window host unavailable")
	}
	target := h.cpuSurface()
	if target == nil {
		h.close()
		runtime.UnlockOSThread()
		return nil, nil, fmt.Errorf("native window host framebuffer unavailable")
	}
	w, a, err := pairNativeHost(h, target, policy)
	if err != nil {
		// pairNativeHost closes both resources and unlocks the owner.
		return nil, nil, err
	}
	return w, a, nil
}

// Suspended reports native minimization/unmapping. Scene publications and
// input can continue, but the owner does not spin presenting hidden frames.
func (w *Window) Suspended() bool { return w.host != nil && w.host.suspended() }

func newNativeHostFixture(width, height int) *nativeWindowHost {
	h := C.voa_host_fixture(C.int(width), C.int(height))
	if h == nil {
		return nil
	}
	return &nativeWindowHost{h}
}
func (h *nativeWindowHost) suspendFixture(v bool) { C.voa_host_suspend_fixture(h.handle, boolInt(v)) }

func (h *nativeWindowHost) utf16Fixture(unit uint16) bool {
	return C.voa_host_utf16_fixture(h.handle, C.uint16_t(unit)) != 0
}
func (h *nativeWindowHost) resetKeyFixture() bool {
	return C.voa_host_key_reset_fixture(h.handle) != 0
}

func (h *nativeWindowHost) pointerFixture(kind int, typ scene.PointerType, id uint64, x, y float64) bool {
	return C.voa_host_pointer_fixture(h.handle, C.int(kind), C.int(typ), C.uint64_t(id), C.double(x), C.double(y)) != 0
}

func (h *nativeWindowHost) setCursor(shape Cursor) bool {
	return C.voa_host_cursor(h.handle, C.int(shape)) != 0
}
func (h *nativeWindowHost) cursorFixture() Cursor {
	return Cursor(C.voa_host_cursor_shape(h.handle))
}

func (h *nativeWindowHost) clipboard(r scene.ClipboardRequest) bool {
	return C.voa_host_clipboard(h.handle, C.uint64_t(r.ID), boolInt(r.Write), (*C.char)(unsafe.Pointer(unsafe.StringData(r.Text))), C.size_t(len(r.Text))) != 0
}
