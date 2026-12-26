//go:build !android && !nativeonly && (legacysdl || sdl3gpu) && (linux || (windows && amd64))

package platform

/*
#include "native.h"
static int post_frame_wake(uint32_t kind) {
    SDL_Event e;
    memset(&e, 0, sizeof(e));
    e.type = kind;
    return SDL_PushEvent(&e);
}
#ifndef VOA_SDL3_GPU

int SDL_PeepEvents(SDL_Event*, int, int, uint32_t, uint32_t);
#endif

// Leave text, keys and pointer input in SDL until the actor can accept them.
static int pump_lifecycle(void){
 SDL_Event e;
 SDL_PumpEvents();
#ifdef VOA_SDL3_GPU
 int n=SDL_PeepEvents(&e,1,SDL_GETEVENT,SDL_EVENT_QUIT,SDL_EVENT_QUIT);
 if(n!=0)return n;
 return SDL_PeepEvents(&e,1,SDL_GETEVENT,SDL_EVENT_WINDOW_CLOSE_REQUESTED,SDL_EVENT_WINDOW_CLOSE_REQUESTED);
#else
 return SDL_PeepEvents(&e,1,2,0x100,0x100);
#endif
}
static int queue_fixture_text(SDL_Window *w){
 return push_text(w,"abc");
}
static int queue_close(SDL_Window *w){
 SDL_Event e;
 memset(&e,0,sizeof e);
#ifdef VOA_SDL3_GPU
 e.type=SDL_EVENT_WINDOW_CLOSE_REQUESTED;
 e.window.windowID=SDL_GetWindowID(w);
#else
 e.type=0x200;
 uint32_t id=SDL_GetWindowID(w);
 memcpy(e.padding+8,&id,sizeof(id));
 e.padding[12]=14;
#endif
 return SDL_PushEvent(&e);
}
static int queue_quit(void){
 SDL_Event e;
 memset(&e,0,sizeof e);
#ifdef VOA_SDL3_GPU
 e.type=SDL_EVENT_QUIT;
#else
 e.type=0x100;
#endif
 return SDL_PushEvent(&e);
}

*/
import "C"
import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/scene"
	"time"
	"unicode/utf8"
	"unsafe"
)

func (w *Window) queryLegacyMetrics() (DisplayMetrics, bool) {
	var nw, nh, pw, ph C.int
	C.SDL_GetWindowSize(w.w, &nw, &nh)
	if w.cpuPresent != nil {
		width, height, ok := w.cpuPresent.target.size()
		if !ok {
			return DisplayMetrics{}, false
		}
		pw, ph = C.int(width), C.int(height)
	} else if C.voa_GetRendererOutputSize(w.r, &pw, &ph) != 0 {
		return DisplayMetrics{}, false
	}
	if nw <= 0 || nh <= 0 || pw <= 0 || ph <= 0 {
		return DisplayMetrics{}, false
	}
	scale := float64(C.voa_display_scale(w.w))
	if w.fixtureScale != 0 {
		scale = w.fixtureScale
	}
	return NewDisplayMetrics(int(nw), int(nh), int(pw), int(ph), scale), true
}
func (w *Window) resizeLegacyWindow(width, height int) {
	C.SDL_SetWindowSize(w.w, C.int(width), C.int(height))
	C.SDL_PumpEvents()
}
func (w *Window) legacyClipboard(r scene.ClipboardRequest, result *ControlInput) {
	if r.Write {
		s := C.CString(r.Text)
		result.ClipboardOK = C.voa_clipboard_write(s) != 0
		C.free(unsafe.Pointer(s))
	} else {
		var size C.size_t
		s := C.voa_clipboard_read(&size)
		if s != nil {
			if size <= scene.MaxClipboardBytes {
				result.Text = C.GoStringN(s, C.int(size))
				result.ClipboardOK = utf8.ValidString(result.Text)
			}
			C.SDL_free(unsafe.Pointer(s))
		}
	}
}
func legacyWakeKind() uint32 {
	kind := C.SDL_RegisterEvents(1)
	if uint32(kind) == ^uint32(0) {
		kind = 0
	}
	return uint32(kind)
}
func postLegacyWake(kind uint32) bool { return C.post_frame_wake(C.uint32_t(kind)) == 1 }
func (w *Window) pumpLegacyLifecycle() (bool, error) {
	n := C.pump_lifecycle()
	if n < 0 {
		return false, sdlError("lifecycle pump")
	}
	return n != 0 || w.closeRequested(), nil
}
func (w *Window) queueLegacyClose() bool       { return C.queue_close(w.w) == 1 }
func queueLegacyQuit() bool                    { return C.queue_quit() == 1 }
func (w *Window) queueLegacyKey(key int) bool  { return C.push_key(w.w, C.int(key)) == 1 }
func (w *Window) queueLegacyFixtureText() bool { return C.queue_fixture_text(w.w) == 1 }
func (w *Window) queueLegacyClick(x, y float64) bool {
	return C.push_click(w.w, C.int(x), C.int(y)) == 1
}

func (w *Window) queueLegacyResize(width, height int) {
	C.SDL_SetWindowSize(w.w, C.int(width), C.int(height))
}
func (w *Window) timedLegacyPointer(timeout int) (kind int, x, y float64, ticks uint32) {
	var cx, cy C.int
	var stamp C.uint32_t
	kind = int(C.wait_pointer(&cx, &cy, &stamp, C.int(timeout)))
	x, y = w.inputMetrics().NativeToLogical(float64(cx), float64(cy))
	return kind, x, y, uint32(stamp)
}
func (w *Window) queueLegacyPointer(kind int, x, y float64) error {
	x, y = w.inputMetrics().LogicalToNative(x, y)
	if C.push_pointer(w.w, C.int(kind), C.int(x), C.int(y)) != 1 {
		return sdlError("pointer queue")
	}
	return nil
}
func (a *AtlasRenderer) recreateLegacyDrawable(width, height int) error {
	w := a.w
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
func (w *Window) pollLegacyInput(timeout int) NativeInput {
	defer w.armLivePump()()
	var x, y C.double
	var key C.int
	var text [32]C.char
	var wake C.uint32_t
	if w.frameWake != nil {
		wake = C.uint32_t(w.frameWake.kind)
	}
	kind := C.wait_board_wake(&x, &y, &key, &text[0], C.int(timeout), wake)
	if kind == 9 {
		w.frameWake.queued.Store(false)
		kind = 3
	}
	lx, ly := w.inputMetrics().NativeToLogical(float64(x), float64(y))
	return NativeInput{int(kind), lx, ly, int(key), C.GoString(&text[0])}
}
func (w *Window) injectLegacyInput(input NativeInput) (NativeInput, error) {
	var rc C.int
	switch input.Kind {
	case 2:
		x, y := w.inputMetrics().LogicalToNative(input.X, input.Y)
		rc = C.push_click(w.w, C.int(x), C.int(y))
	case 4:
		s := C.CString(input.Text)
		defer C.free(unsafe.Pointer(s))
		rc = C.push_text(w.w, s)
	case 5:
		rc = C.push_key(w.w, C.int(input.Key))
	default:
		return NativeInput{}, fmt.Errorf("unknown input")
	}
	if rc != 1 {
		return NativeInput{}, sdlError("inject")
	}
	for until := time.Now().Add(time.Second); time.Now().Before(until); {
		e := w.PollInput(50)
		if e.Kind == input.Kind {
			return e, nil
		}
	}
	return NativeInput{}, fmt.Errorf("input timed out")
}
func (w *Window) pollLegacyControl(timeout, latest int) ControlInput {
	defer w.armLivePump()()
	var x, y, wheel C.double
	var key, mod, repeat C.int
	var txt [32]C.char
	var wake C.uint32_t
	if w.frameWake != nil {
		wake = C.uint32_t(w.frameWake.kind)
	}
	if len(w.clipboardResults) > 0 {
		timeout = 0
	}
	k := int(C.wait_control_wake(&x, &y, &wheel, &key, &mod, &repeat, &txt[0], C.int(timeout), wake, C.int(latest)))
	if k == 9 {
		w.frameWake.queued.Store(false)
		k = 3
	}
	if k == 0 && len(w.clipboardResults) > 0 {
		e := w.clipboardResults[0]
		w.clipboardResults[0] = ControlInput{}
		w.clipboardResults = w.clipboardResults[1:]
		return e
	}
	lx, ly := w.inputMetrics().NativeToLogical(float64(x), float64(y))
	return ControlInput{Kind: k, X: lx, Y: ly, ScrollY: float64(wheel), Key: int(key), Shift: int(mod)&3 != 0, Ctrl: int(mod)&0xc0 != 0 && int(mod)&0x300 == 0, Repeat: repeat != 0, Text: C.GoString(&txt[0])}
}
func (w *Window) injectLegacyControl(e ControlInput) (ControlInput, error) {
	var rc C.int
	x, y := w.inputMetrics().LogicalToNative(e.X, e.Y)
	switch e.Kind {
	case 2:
		rc = C.push_click(w.w, C.int(x), C.int(y))
	case 4:
		t := C.CString(e.Text)
		defer C.free(unsafe.Pointer(t))
		rc = C.push_text(w.w, t)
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
		rc = C.push_control_key(w.w, C.int(e.Key), C.int(mod), C.int(rep))
	case 6:
		rc = C.push_pointer(w.w, 3, C.int(x), C.int(y))
	case 7:
		rc = C.push_pointer(w.w, 2, C.int(x), C.int(y))
	case 10:
		rc = C.push_control_wheel(w.w, C.double(x), C.double(y), C.double(e.ScrollY))
	default:
		return ControlInput{}, fmt.Errorf("unsupported synthetic event")
	}
	if rc != 1 {
		return ControlInput{}, sdlError("inject control")
	}
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); {
		v := w.PollControl(50)
		if v.Kind == e.Kind {
			return v, nil
		}
	}
	return ControlInput{}, fmt.Errorf("control event timeout")
}

func (w *Window) queueLegacyText(text string) bool {
	v := C.CString(text)
	defer C.free(unsafe.Pointer(v))
	return C.push_text(w.w, v) == 1
}
