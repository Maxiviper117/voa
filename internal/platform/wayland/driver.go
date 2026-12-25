//go:build linux && nativewayland

// Package wayland owns the native Wayland XDG shell, shared-memory buffers,
// and owner-thread event dispatch independently of Voa's renderer.
package wayland

/*
#cgo LDFLAGS: -lwayland-client -lwayland-cursor -lxkbcommon -lcairo -lpango-1.0 -lpangocairo-1.0 -lgobject-2.0 -lm -pthread
#include <stdlib.h>
#include "host.h"
*/
import "C"

import (
	"fmt"
	"image"
	"math"
	"strings"
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/Maxiviper117/voa/internal/scene"
)

// Host owns a Wayland connection and surface. All methods except Wake are
// owner-thread-only. Wake must be joined before Close.
type Host struct {
	h     *C.VoaWL
	rects []C.VoaWLRect
}

// Metrics describes surface-local units, real framebuffer pixels, and scale.
type Metrics struct {
	LogicalWidth, LogicalHeight, Width, Height, Scale120, Refresh int
	Suspended                                                     bool
}

// Open establishes a real Wayland connection and waits for initial configure.
func Open(title string, w, h int) (*Host, error) {
	if w < 1 || h < 1 || w > 16384 || h > 16384 || int64(w)*int64(h) > 32<<20 {
		return nil, fmt.Errorf("invalid Wayland window size")
	}
	name := C.CString(title)
	defer C.free(unsafe.Pointer(name))
	handle := C.voa_wl_open(name, C.int(w), C.int(h))
	if handle == nil {
		return nil, fmt.Errorf("Wayland XDG shell unavailable or initial configure failed")
	}
	return &Host{h: handle}, nil
}
func openFixture(w, h int) (*Host, error) {
	p := C.voa_wl_fixture(C.int(w), C.int(h))
	if p == nil {
		return nil, fmt.Errorf("Wayland buffer fixture unavailable")
	}
	return &Host{h: p}, nil
}

// Close destroys the surface, owned buffers, and display connection.
func (h *Host) Close() {
	if h.h != nil {
		C.voa_wl_close(h.h)
		h.h = nil
	}
}

// Metrics returns the current configured logical and physical drawable size.
func (h *Host) Metrics() (Metrics, bool) {
	var m C.VoaWLMetrics
	if h.h == nil || C.voa_wl_metrics(h.h, &m) == 0 {
		return Metrics{}, false
	}
	return Metrics{int(m.lw), int(m.lh), int(m.pw), int(m.ph), int(m.scale120), int(m.refresh), m.suspended != 0}, true
}

// Pump dispatches native events and waits for the requested bounded interval.
func (h *Host) Pump(timeout int) error {
	if h.h == nil || C.voa_wl_pump(h.h, C.int(max(0, timeout))) == 0 {
		return fmt.Errorf("Wayland connection/event pump failed")
	}
	return nil
}

// Wake wakes the owner's native event wait from another thread.
func (h *Host) Wake() bool { return h.h != nil && C.voa_wl_wake(h.h) != 0 }

// TakeWake consumes a pending cross-thread notification.
func (h *Host) TakeWake() bool { return h.h != nil && C.voa_wl_take_wake(h.h) != 0 }

// Changed observes compositor configure, scale or expose requests.
func (h *Host) Changed(consume bool) bool {
	return h.h != nil && C.voa_wl_changed(h.h, flag(consume)) != 0
}

// Closing reports a native close or terminal connection error.
func (h *Host) Closing() bool { return h.h == nil || C.voa_wl_closing(h.h) != 0 }

// Expose requests an owner-thread redraw.
func (h *Host) Expose() bool { return h.h != nil && C.voa_wl_expose(h.h) != 0 }

// Resize requests a client-selected surface-local extent. Actual compositor
// configure remains authoritative.
func (h *Host) Resize(w, height int) bool {
	return h.h != nil && w > 0 && height > 0 && w <= 16384 && height <= 16384 && C.voa_wl_resize(h.h, C.int(w), C.int(height)) != 0
}

// Submit transfers the latest source pixels into a released compositor buffer.
// Returns actual copied pixels (including stale-slot catchup), whether a frame
// was committed, and a terminal error. A busy return transfers zero pixels.
func (h *Host) Submit(pixels []uint32, w, height int, dirty []image.Rectangle) (int, bool, error) {
	if h.h == nil || w < 1 || height < 1 || w > 16384 || height > 16384 || int64(w)*int64(height) > 32<<20 || len(pixels) != w*height || len(dirty) == 0 || len(dirty) > w*height {
		return 0, false, fmt.Errorf("invalid Wayland framebuffer")
	}
	h.rects = h.rects[:0]
	bounds := image.Rect(0, 0, w, height)
	for _, r := range dirty {
		if r.Empty() || !r.In(bounds) {
			return 0, false, fmt.Errorf("invalid Wayland framebuffer damage")
		}
		h.rects = append(h.rects, C.VoaWLRect{x: C.int(r.Min.X), y: C.int(r.Min.Y), w: C.int(r.Dx()), h: C.int(r.Dy())})
	}
	var copied C.int
	switch C.voa_wl_submit(h.h, (*C.uint32_t)(unsafe.Pointer(&pixels[0])), C.int(w), C.int(height), &h.rects[0], C.int(len(h.rects)), &copied) {
	case C.VOA_WL_COMMITTED:
		return int(copied), true, nil
	case C.VOA_WL_BUSY:
		return 0, false, nil
	default:
		return 0, false, fmt.Errorf("Wayland shared-memory submission failed")
	}
}

// Read returns the latest committed shared-memory buffer, not compositor scanout.
func (h *Host) Read(pixels []uint32, w, height int) error {
	if h.h == nil || w < 1 || height < 1 || w > 16384 || height > 16384 || int64(w)*int64(height) > 32<<20 || len(pixels) != w*height || C.voa_wl_read(h.h, (*C.uint32_t)(unsafe.Pointer(&pixels[0])), C.int(w), C.int(height)) == 0 {
		return fmt.Errorf("Wayland committed buffer readback unavailable")
	}
	return nil
}
func flag(v bool) C.int {
	if v {
		return 1
	}
	return 0
}
func (h *Host) configure(serial uint32, w, height int, suspended bool) bool {
	return C.voa_wl_fixture_configure(h.h, C.uint32_t(serial), C.int(w), C.int(height), flag(suspended)) != 0
}
func (h *Host) scale(v int) bool   { return C.voa_wl_fixture_scale(h.h, C.int(v)) != 0 }
func (h *Host) release(i int) bool { return C.voa_wl_fixture_release(h.h, C.int(i)) != 0 }
func (h *Host) lastSlot() int      { return int(C.voa_wl_fixture_last_slot(h.h)) }
func (h *Host) busy() int          { return int(C.voa_wl_fixture_busy(h.h)) }
func (h *Host) acked() uint32      { return uint32(C.voa_wl_fixture_acked(h.h)) }

// Stats measures actual buffer commits, compositor releases and copied pixels.
type Stats struct {
	Commits, Releases, Copied, GPUStages uint64
	Busy, Last                           int
}

// Stats returns current compositor-buffer ownership counters.
func (h *Host) Stats() Stats {
	if h.h == nil {
		return Stats{}
	}
	s := C.voa_wl_stats(h.h)
	return Stats{uint64(s.commits), uint64(s.releases), uint64(s.copied), uint64(s.gpuStages), int(s.busy), int(s.last)}
}

func (h *Host) readSlot(i int, out []uint32, w, height int) bool {
	return len(out) == w*height && len(out) > 0 && C.voa_wl_fixture_read_slot(h.h, C.int(i), (*C.uint32_t)(unsafe.Pointer(&out[0])), C.int(w), C.int(height)) != 0
}

// NextInput consumes the ordered native seat queue. Only adjacent absolute
// motion events for the same contact may be sampled together.
func (h *Host) NextInput(latest bool) (scene.ControlInput, bool) {
	var e C.VoaWLInput
	if h.h == nil || C.voa_wl_input_next(h.h, flag(latest), &e) == 0 {
		return scene.ControlInput{}, false
	}
	text := ""
	if e.payload == nil && e.payload_size > 0 && e.payload_size < C.size_t(len(e.text)) {
		text = C.GoStringN(&e.text[0], C.int(e.payload_size))
	}
	if e.payload != nil {
		text = C.GoStringN(e.payload, C.int(e.payload_size))
		C.free(unsafe.Pointer(e.payload))
	}
	if int(e.kind) == scene.IMEUpdateKind {
		u := scene.DecodeIMEUpdate(text, scene.IMEWire{CommitSize: uint32(e.ime_commit_size), DeleteBefore: uint32(e.ime_delete_before), DeleteAfter: uint32(e.ime_delete_after), Begin: int(e.ime_cursor_begin), End: int(e.ime_cursor_end), CommitPresent: e.ime_commit_present != 0, CaretMode: int(e.ime_caret_mode), CaretDelta: int(e.ime_caret_delta), ContextRevision: uint64(e.ime_context_revision), RangeFlags: int(e.ime_range_flags), ReplaceStart: int(e.ime_replace_start), ReplaceEnd: int(e.ime_replace_end), MarkStart: int(e.ime_mark_start), MarkEnd: int(e.ime_mark_end), SelectionCursor: int(e.ime_selection_cursor), SelectionAnchor: int(e.ime_selection_anchor), VisualCursor: int(e.ime_visual_cursor), VisualAnchor: int(e.ime_visual_anchor)})
		return scene.ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: uint64(e.ime_generation), IMESerial: uint64(e.ime_serial), IMEUpdate: u}, true
	}
	if int(e.kind) == scene.DropInputKind {
		d, ok := scene.DecodeDrop(uint64(e.drop_id), uint64(e.drop_revision), uint64(e.drop_serial), scene.DropFormat(e.drop_format), e.drop_uri_list != 0, text)
		if !ok {
			h.DropAck(uint64(e.drop_serial), false)
			return scene.ControlInput{Kind: 3}, true
		}
		d.Expires = time.Now().Add(time.Duration(e.drop_deadline) * time.Millisecond)
		return scene.ControlInput{Kind: scene.DropInputKind, Drop: &d}, true
	}
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		if int(e.kind) == scene.ClipboardResultKind {
			return scene.ControlInput{Kind: scene.ClipboardResultKind, ClipboardID: uint64(e.clipboard_id)}, true
		}
		return scene.ControlInput{Kind: 3}, true
	}
	return scene.ControlInput{Kind: int(e.kind), Key: int(e.key), Shift: e.shift != 0, Repeat: e.repeat != 0, Ctrl: e.ctrl != 0, ClipboardID: uint64(e.clipboard_id), ClipboardOK: e.clipboard_ok != 0, IMEGeneration: uint64(e.ime_generation), IMESerial: uint64(e.ime_serial), PointerID: uint64(e.pointer_id), PointerType: scene.PointerType(e.pointer_type), Primary: e.primary != 0, X: float64(e.x), Y: float64(e.y), ScrollY: float64(e.wheel), Text: text}, true
}

// Inject enqueues an explicitly supplied fixture/control event in the same
// ordered queue as compositor input.
func (h *Host) Inject(e scene.ControlInput) bool {
	if h.h == nil || e.Kind <= 0 || e.Kind == 9 || e.Drop != nil || len(e.Text) > scene.MaxClipboardBytes || !utf8.ValidString(e.Text) || strings.ContainsRune(e.Text, 0) {
		return false
	}
	in := C.VoaWLInput{kind: C.int(e.Kind), key: C.int(e.Key), shift: flag(e.Shift), repeat: flag(e.Repeat), ctrl: flag(e.Ctrl), clipboard_id: C.uint64_t(e.ClipboardID), clipboard_ok: flag(e.ClipboardOK), ime_generation: C.uint64_t(e.IMEGeneration), ime_serial: C.uint64_t(e.IMESerial), pointer_id: C.uint64_t(e.PointerID), pointer_type: C.int(e.PointerType), primary: flag(e.Primary), x: C.double(e.X), y: C.double(e.Y), wheel: C.double(e.ScrollY)}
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
		in.ime_commit_present, in.ime_caret_mode, in.ime_caret_delta = flag(wire.CommitPresent), C.int(wire.CaretMode), C.int(wire.CaretDelta)
		in.ime_context_revision, in.ime_range_flags = C.uint64_t(wire.ContextRevision), C.int(wire.RangeFlags)
		in.ime_replace_start, in.ime_replace_end = C.int(wire.ReplaceStart), C.int(wire.ReplaceEnd)
		in.ime_mark_start, in.ime_mark_end = C.int(wire.MarkStart), C.int(wire.MarkEnd)
		in.ime_selection_cursor, in.ime_selection_anchor = C.int(wire.SelectionCursor), C.int(wire.SelectionAnchor)
		in.ime_visual_cursor, in.ime_visual_anchor = C.int(wire.VisualCursor), C.int(wire.VisualAnchor)
	}
	return C.voa_wl_input_inject(h.h, in, (*C.char)(unsafe.Pointer(unsafe.StringData(text))), C.size_t(len(text))) != 0
}

// Cursor selects a system cursor theme shape using the current pointer-enter serial.
func (h *Host) Cursor(shape int) bool { return h.h != nil && C.voa_wl_cursor(h.h, C.int(shape)) != 0 }
func (h *Host) fixtureLayout(layout, variant string) bool {
	l, v := C.CString(layout), C.CString(variant)
	defer C.free(unsafe.Pointer(l))
	defer C.free(unsafe.Pointer(v))
	return C.voa_wl_fixture_layout(h.h, l, v) != 0
}
func (h *Host) fixtureMods(shift, ctrl, altgr bool, group int) bool {
	return C.voa_wl_fixture_mods(h.h, flag(shift), flag(ctrl), flag(altgr), C.int(group)) != 0
}
func (h *Host) fixtureKey(name string, down bool, at int64) bool {
	n := C.CString(name)
	defer C.free(unsafe.Pointer(n))
	return C.voa_wl_fixture_key(h.h, n, flag(down), C.int64_t(at)) != 0
}
func (h *Host) fixturePointer(kind, typ int, id uint64, x, y float64) bool {
	return C.voa_wl_fixture_input_pointer(h.h, C.int(kind), C.int(typ), C.uint64_t(id), C.double(x), C.double(y)) != 0
}
func (h *Host) fixtureRepeat(rate, delay int) {
	C.voa_wl_fixture_repeat(h.h, C.int(rate), C.int(delay))
}
func (h *Host) fixtureTick(at int64) { C.voa_wl_fixture_tick(h.h, C.int64_t(at)) }
func (h *Host) fixtureWheel(x, y, axis float64, discrete, value120 int32) bool {
	return C.voa_wl_fixture_wheel(h.h, C.double(x), C.double(y), C.double(axis), C.int32_t(discrete), C.int32_t(value120)) != 0
}

func (h *Host) fixtureTouchCancel() { C.voa_wl_fixture_touch_cancel(h.h) }

// Clipboard starts one explicitly requested native data-device transfer.
// A successful return means accepted for processing, not clipboard ownership.
func (h *Host) Clipboard(r scene.ClipboardRequest) bool {
	if h.h == nil || r.ID == 0 || len(r.Text) > scene.MaxClipboardBytes || !utf8.ValidString(r.Text) || strings.ContainsRune(r.Text, 0) {
		return false
	}
	return C.voa_wl_clipboard(h.h, C.uint64_t(r.ID), flag(r.Write), (*C.char)(unsafe.Pointer(unsafe.StringData(r.Text))), C.size_t(len(r.Text))) != 0
}
func (h *Host) fixtureDataEnable()      { C.voa_wl_fixture_data_enable(h.h) }
func (h *Host) fixtureDataFocus(f bool) { C.voa_wl_fixture_data_focus(h.h, flag(f)) }
func (h *Host) fixtureDataSerial(serial uint32, at int64) {
	C.voa_wl_fixture_data_serial(h.h, C.uint32_t(serial), C.int64_t(at))
}
func (h *Host) fixtureDataRequest(id uint64, write bool, text string, at int64) bool {
	return C.voa_wl_fixture_data_request(h.h, C.uint64_t(id), flag(write), (*C.char)(unsafe.Pointer(unsafe.StringData(text))), C.size_t(len(text)), C.int64_t(at)) != 0
}
func (h *Host) fixtureDataConfirm(mode int) bool {
	return C.voa_wl_fixture_data_confirm(h.h, C.int(mode)) != 0
}
func (h *Host) fixtureDataRead(id uint64, at int64) int {
	return int(C.voa_wl_fixture_data_read(h.h, C.uint64_t(id), C.int64_t(at)))
}
func (h *Host) fixtureDataSend(at int64) int {
	return int(C.voa_wl_fixture_data_send(h.h, C.int64_t(at)))
}

// DropZones publishes the exact presented, clipped drop regions.
func (h *Host) DropZones(z []scene.DropZone) bool {
	if h.h == nil || len(z) > 256 {
		return false
	}
	if len(z) == 0 {
		return C.voa_wl_drop_zones(h.h, nil, 0) != 0
	}
	native := make([]C.VoaWLDropZone, len(z))
	for i, p := range z {
		native[i] = C.VoaWLDropZone{id: C.uint64_t(p.ID), revision: C.uint64_t(p.Revision), formats: C.int(p.Formats), x: C.double(p.Bounds.X), y: C.double(p.Bounds.Y), w: C.double(p.Bounds.W), h: C.double(p.Bounds.H)}
	}
	return C.voa_wl_drop_zones(h.h, &native[0], C.size_t(len(native))) != 0
}

// DropAck acknowledges only an exact, still-pending actor drop receipt.
func (h *Host) DropAck(serial uint64, accepted bool) bool {
	return h.h != nil && C.voa_wl_drop_ack(h.h, C.uint64_t(serial), flag(accepted)) != 0
}
func (h *Host) fixtureDropEnter(formats scene.DropFormat, copy bool, x, y float64) scene.DropFormat {
	return scene.DropFormat(C.voa_wl_fixture_drop_enter(h.h, C.int(formats), flag(copy), C.double(x), C.double(y)))
}
func (h *Host) fixtureDropBegin(at int64) int {
	return int(C.voa_wl_fixture_drop_begin(h.h, C.int64_t(at)))
}
func (h *Host) fixtureDropLeave()           { C.voa_wl_fixture_drop_leave(h.h) }
func (h *Host) fixtureDropFinished() uint64 { return uint64(C.voa_wl_fixture_drop_finished(h.h)) }

// GPUHandles borrows the real Wayland display and surface until Close. Explicit
// memory fixtures cannot provide a fake native Vulkan surface.
func (h *Host) GPUHandles() (uintptr, uintptr, bool) {
	var d, s C.uintptr_t
	if h.h == nil || C.voa_wl_gpu_handles(h.h, &d, &s) == 0 {
		return 0, 0, false
	}
	return uintptr(d), uintptr(s), true
}

// PrepareGPU stages acknowledged logical geometry for the next Vulkan WSI
// commit. False means a suspended or stale extent, not a CPU fallback.
func (h *Host) PrepareGPU(w, height int) (bool, error) {
	if h.h == nil || w < 1 || height < 1 || w > 16384 || height > 16384 {
		return false, fmt.Errorf("invalid Wayland GPU extent")
	}
	switch C.voa_wl_gpu_prepare(h.h, C.int(w), C.int(height)) {
	case C.VOA_WL_COMMITTED:
		return true, nil
	case C.VOA_WL_BUSY:
		return false, nil
	default:
		return false, fmt.Errorf("Wayland GPU geometry unavailable")
	}
}

// IMEFocus sends the presented editor's surface-local rectangle and (only
// when explicitly permitted) bounded committed surrounding text.
func (h *Host) IMEFocus(f scene.IMEFocus) bool {
	if h.h == nil {
		return false
	}
	b := f.Caret
	valid := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= -1<<30 && v <= 1<<30 }
	if f.Generation != 0 && (!valid(b.X) || !valid(b.Y) || !valid(b.W) || !valid(b.H) || b.W < 0 || b.H < 0) {
		return false
	}
	var text string
	var cursor, anchor int
	offered := f.Surrounding != nil
	if offered {
		v := f.Surrounding
		if len(v.Text) > 4000 || !scene.ValidIMEText(v.Text) || !scene.ByteBoundary(v.Text, v.Cursor) || !scene.ByteBoundary(v.Text, v.Anchor) {
			return false
		}
		text, cursor, anchor = v.Text, v.Cursor, v.Anchor
	}
	return C.voa_wl_ime_focus(h.h, C.uint64_t(f.Session), C.uint64_t(f.Generation),
		C.int(math.Floor(b.X)), C.int(math.Floor(b.Y)), C.int(max(1, math.Ceil(b.W))), C.int(max(1, math.Ceil(b.H))),
		(*C.char)(unsafe.Pointer(unsafe.StringData(text))), C.size_t(len(text)), flag(offered), C.int(cursor), C.int(anchor)) != 0
}

// IMEReady releases the actor receipt barrier before the next native event.
func (h *Host) IMEReady() {
	if h.h != nil {
		C.voa_wl_ime_ready(h.h)
	}
}

type imeStats struct {
	Serial                                                    uint32
	Generation, Enables, Disables, Commits, Batches, Rejected uint64
	Entered, Mismatch, Offered                                bool
	X, Y, W, H, Cursor, Anchor                                int
}

func (h *Host) imeStats() imeStats {
	s := C.voa_wl_ime_stats(h.h)
	return imeStats{uint32(s.serial), uint64(s.generation), uint64(s.enables), uint64(s.disables), uint64(s.commits), uint64(s.batches), uint64(s.rejected),
		s.entered != 0, s.mismatch != 0, s.offered != 0, int(s.x), int(s.y), int(s.w), int(s.h), int(s.cursor), int(s.anchor)}
}
func (h *Host) fixtureIME(op int) { C.voa_wl_fixture_ime(h.h, C.int(op)) }
func (h *Host) fixtureIMEPreedit(text string, a, b int) {
	s := C.CString(text)
	defer C.free(unsafe.Pointer(s))
	C.voa_wl_fixture_ime_preedit(h.h, s, C.int(a), C.int(b))
}
func (h *Host) fixtureIMECommit(text string) {
	s := C.CString(text)
	defer C.free(unsafe.Pointer(s))
	C.voa_wl_fixture_ime_commit(h.h, s)
}
func (h *Host) fixtureIMEDelete(a, b uint32) {
	C.voa_wl_fixture_ime_delete(h.h, C.uint32_t(a), C.uint32_t(b))
}
func (h *Host) fixtureIMEDone(serial uint32) { C.voa_wl_fixture_ime_done(h.h, C.uint32_t(serial)) }

// GPUPresentHook returns a borrowed native owner-thread callback. The Vulkan
// driver invokes it only after acquiring and submitting a swapchain image,
// immediately around QueuePresentKHR. The driver must close before Host.
func (h *Host) GPUPresentHook() (uintptr, uintptr) {
	if h.h == nil {
		return 0, 0
	}
	return uintptr(C.voa_wl_gpu_present_hook()), uintptr(C.voa_wl_gpu_present_context(h.h))
}

type decorGeometry struct {
	Client, Maximized, Fullscreen, Active bool
	Border, Title, W, H, Scale            int
	Window                                image.Rectangle
	Parts                                 [4]image.Rectangle
}

func (h *Host) fixtureDecorGeometry() decorGeometry {
	var g C.VoaWLDecorGeometry
	if C.voa_wl_decor_geometry(h.h, &g) == 0 {
		return decorGeometry{}
	}
	rect := func(r C.VoaWLDecorRect) image.Rectangle {
		return image.Rect(int(r.x), int(r.y), int(r.x+r.w), int(r.y+r.h))
	}
	out := decorGeometry{Client: g.client != 0, Maximized: g.maximized != 0, Fullscreen: g.fullscreen != 0, Active: g.active != 0, Border: int(g.border), Title: int(g.title), W: int(g.w), H: int(g.h), Scale: int(g.scale), Window: rect(g.window)}
	for i, r := range g.part {
		out.Parts[i] = rect(r)
	}
	return out
}

type decorStats struct {
	Reservations, Stages, Commits, Releases, Actions uint64
	Busy, Reserved, LastAction, LastEdge             int
	Close                                            bool
}

func (h *Host) fixtureDecorStats() decorStats {
	s := C.voa_wl_decor_stats(h.h)
	return decorStats{uint64(s.reservations), uint64(s.stages), uint64(s.commits), uint64(s.releases), uint64(s.actions), int(s.busy), int(s.reserved), int(s.lastAction), int(s.lastEdge), s.close != 0}
}
func (h *Host) fixtureDecorConfigure(serial uint32, client, maximized, fullscreen, active bool, w, height int) bool {
	return C.voa_wl_fixture_decor_configure(h.h, C.uint32_t(serial), flag(client), flag(maximized), flag(fullscreen), flag(active), C.int(w), C.int(height)) != 0
}
func (h *Host) fixtureDecorHit(part int, x, y float64) (int, int) {
	var edge C.int
	a := C.voa_wl_fixture_decor_hit(h.h, C.int(part), C.double(x), C.double(y), &edge)
	return int(a), int(edge)
}
func (h *Host) fixtureDecorPress(serial uint32, part int, x, y float64, time uint32, right, touch bool) {
	C.voa_wl_fixture_decor_press(h.h, C.uint32_t(serial), C.int(part), C.double(x), C.double(y), C.uint32_t(time), flag(right), flag(touch))
}
func (h *Host) fixtureDecorReleasePress(part int, x, y float64, touch bool) {
	C.voa_wl_fixture_decor_release_press(h.h, C.int(part), C.double(x), C.double(y), flag(touch))
}
func (h *Host) fixtureDecorCancel(touch bool) { C.voa_wl_fixture_decor_cancel(h.h, flag(touch)) }
func (h *Host) fixtureDecorRelease(part, slot int) bool {
	return C.voa_wl_fixture_decor_release(h.h, C.int(part), C.int(slot)) != 0
}
func (h *Host) fixtureDecorPixel(part, x, y int) (uint32, bool) {
	var p C.uint32_t
	ok := C.voa_wl_fixture_decor_pixel(h.h, C.int(part), C.int(x), C.int(y), &p) != 0
	return uint32(p), ok
}

func (h *Host) fixtureGPUPhase(phase int) bool {
	return C.voa_wl_fixture_gpu_present_phase(h.h, C.int(phase)) != 0
}

func (h *Host) fixtureDecorCaps(caps int) { C.voa_wl_fixture_decor_caps(h.h, C.int(caps)) }
