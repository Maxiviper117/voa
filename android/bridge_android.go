//go:build android && cgo

package android

/*
#cgo LDFLAGS: -landroid -llog
#include <stdint.h>
#include <stdlib.h>
void voa_app_log(const char *message);
int voa_app_fonts(uintptr_t env, uintptr_t provider, const uint8_t *data, int size);
int voa_app_dead_char(uintptr_t env, int accent, int base);
void voa_app_notify_ime(uintptr_t env, uintptr_t activity);
void voa_app_notify_clipboard(uintptr_t env, uintptr_t activity);
void voa_app_notify_accessibility(uintptr_t env, uintptr_t activity);
uintptr_t voa_app_accessibility_bytes(uintptr_t env, const uint8_t *data, int length);
uintptr_t voa_app_clipboard_job(uintptr_t env,uint64_t id,int write,const uint16_t *text,int length);
uintptr_t voa_app_ime_snapshot(uintptr_t env, uint64_t token, int active, int full, int depth, int cursor, int anchor, int markStart, int markEnd, const uint16_t *text, int length);
*/
import "C"
import (
	"context"
	"fmt"
	"runtime"
	"runtime/cgo"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/Maxiviper117/voa/internal/nativehost"
	"github.com/Maxiviper117/voa/internal/platform/androidfont"
	"github.com/Maxiviper117/voa/internal/platform/androidhost"
	"github.com/Maxiviper117/voa/internal/platform/androidsurface"
	"github.com/Maxiviper117/voa/internal/scene"
)

func log(s string) { p := C.CString(s); defer C.free(unsafe.Pointer(p)); C.voa_app_log(p) }
func host(handle C.uintptr_t) *androidhost.Host {
	return cgo.Handle(handle).Value().(*session).host
}
func ok(v bool) C.int {
	if v {
		return 1
	}
	return 0
}

//export voaAppCreate
func voaAppCreate(refresh C.int) C.uintptr_t {
	s := programs.session(int(refresh))
	if s == nil {
		log("no Android app registered")
		return 0
	}
	s.fontWire = appFonts.freeze()
	return C.uintptr_t(cgo.NewHandle(s))
}

//export voaAppRun
func voaAppRun(handle, env, provider, activity C.uintptr_t) C.int {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s := cgo.Handle(handle).Value().(*session)
	if !s.begin() {
		return 0
	}
	h := s.host
	if len(s.fontWire) > 0 && C.voa_app_fonts(env, provider, (*C.uint8_t)(unsafe.Pointer(&s.fontWire[0])), C.int(len(s.fontWire))) == 0 {
		log("Android bundled font family initialization failed")
		h.Close()
		return 0
	}
	h.ObserveIME(func() { C.voa_app_notify_ime(env, activity) })
	defer h.ObserveIME(nil)
	h.ObserveClipboard(func() { C.voa_app_notify_clipboard(env, activity) })
	defer h.ObserveClipboard(nil)
	h.ObserveAccessibility(func() { C.voa_app_notify_accessibility(env, activity) })
	defer h.ObserveAccessibility(nil)
	fonts := androidfont.SceneFonts{Cache: androidfont.NewCache(androidfont.FromCallback(uintptr(env), uintptr(provider)))}
	painter, e := nativehost.NewCPUPainter(h, fonts)
	if e != nil {
		log(e.Error())
		h.Stop()
		return 0
	}
	log("running registered Voa app.Program on Android native SurfaceView")
	if e = s.run(context.Background(), h, painter, func(e error) { log(e.Error()) }); e != nil {
		log(e.Error())
		return 0
	}
	log("native app stopped")
	return 1
}

//export voaAppAttach
func voaAppAttach(handle C.uintptr_t, epoch C.uint64_t, env, surface C.uintptr_t, w, h C.int, density C.float, resize C.int) C.int {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	info := androidsurface.Info{Epoch: uint64(epoch), Width: int(w), Height: int(h), Density: float64(density)}
	if !info.Valid() {
		return 0
	}
	native, e := androidsurface.FromSurface(uintptr(env), uintptr(surface))
	if e != nil {
		log(e.Error())
		return 0
	}
	var accepted bool
	if resize != 0 {
		accepted = host(handle).Resize(info, native)
	} else {
		accepted = host(handle).Attach(info, native)
	}
	if accepted {
		log(fmt.Sprintf("surface %d attached %dx%d @ %.2f", info.Epoch, info.Width, info.Height, info.Density))
	}
	return ok(accepted)
}

//export voaAppDetach
func voaAppDetach(handle C.uintptr_t, epoch C.uint64_t) {
	host(handle).Detach(uint64(epoch))
	log(fmt.Sprintf("surface %d drained", uint64(epoch)))
}

//export voaAppRequestRedraw
func voaAppRequestRedraw(handle C.uintptr_t, epoch C.uint64_t) C.uint64_t {
	ticket, accepted := host(handle).Redraw(uint64(epoch))
	if !accepted {
		return 0
	}
	return C.uint64_t(ticket)
}

//export voaAppAwaitRedraw
func voaAppAwaitRedraw(handle C.uintptr_t, epoch, ticket C.uint64_t) C.int {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	return ok(host(handle).WaitRedraw(ctx, uint64(epoch), uint64(ticket)))
}

//export voaAppTouch
func voaAppTouch(handle C.uintptr_t, epoch, id C.uint64_t, kind C.int, x, y C.float) C.int {
	return ok(host(handle).Touch(uint64(epoch), uint64(id), int(kind), float64(x), float64(y)))
}

//export voaAppHardwareKey
func voaAppHardwareKey(handle, env C.uintptr_t, epoch, token C.uint64_t, device, code, scalar, shift, ctrl, repeat C.int) C.int {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	return ok(host(handle).HardwareKeyNative(uint64(epoch), uint64(token), int(device), int(code), rune(scalar), shift != 0, ctrl != 0, repeat != 0,
		func(accent, base rune) rune { return rune(C.voa_app_dead_char(env, C.int(accent), C.int(base))) }))
}

//export voaAppStop
func voaAppStop(handle C.uintptr_t) { host(handle).Stop() }

//export voaAppDestroy
func voaAppDestroy(handle C.uintptr_t) { cgo.Handle(handle).Delete() }

//export voaAppIMEState
func voaAppIMEState(handle, env C.uintptr_t) C.uintptr_t {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s := host(handle).IMESnapshot()
	v := s.View
	if !s.Full {
		v.Cursor, v.Anchor = -1, -1
	}
	start, end := -1, -1
	if v.Marked {
		start, end = v.MarkStart, v.MarkEnd
	}
	u := utf16.Encode([]rune(v.Text))
	var ptr *C.uint16_t
	if len(u) > 0 {
		ptr = (*C.uint16_t)(unsafe.Pointer(&u[0]))
	}
	return C.voa_app_ime_snapshot(env, C.uint64_t(s.Token), ok(s.Active), ok(s.Full), C.int(s.Depth), C.int(v.Cursor), C.int(v.Anchor), C.int(start), C.int(end), ptr, C.int(len(u)))
}

//export voaAppIMEEdit
func voaAppIMEEdit(handle C.uintptr_t, token C.uint64_t, op C.int, units *C.uint16_t, length, a, b C.int) C.int {
	if length < 0 || length > 8096 || (length > 0 && units == nil) {
		return 0
	}
	s := unsafe.Slice((*uint16)(unsafe.Pointer(units)), int(length))
	// Java CharSequence can contain unmatched UTF-16 surrogates. Reject, never
	// silently substitute U+FFFD for malformed input.
	for i := 0; i < len(s); i++ {
		if s[i] >= 0xd800 && s[i] <= 0xdbff {
			if i+1 >= len(s) || s[i+1] < 0xdc00 || s[i+1] > 0xdfff {
				return 0
			}
			i++
		} else if s[i] >= 0xdc00 && s[i] <= 0xdfff {
			return 0
		}
	}
	return ok(host(handle).EditIME(uint64(token), androidhost.IMEOperation(op), string(utf16.Decode(s)), int(a), int(b)))
}

//export voaAppFocusLost
func voaAppFocusLost(handle C.uintptr_t) { host(handle).NativeFocusLost() }

//export voaAppClipboardAction
func voaAppClipboardAction(handle C.uintptr_t, token C.uint64_t, key C.int) C.int {
	return ok(host(handle).ClipboardAction(uint64(token), int(key)))
}

//export voaAppTakeClipboard
func voaAppTakeClipboard(handle, env C.uintptr_t) C.uintptr_t {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, accepted := host(handle).TakeClipboardRequest()
	if !accepted {
		return 0
	}
	u := utf16.Encode([]rune(r.Text))
	var ptr *C.uint16_t
	if len(u) > 0 {
		ptr = (*C.uint16_t)(unsafe.Pointer(&u[0]))
	}
	return C.voa_app_clipboard_job(env, C.uint64_t(r.ID), ok(r.Write), ptr, C.int(len(u)))
}

//export voaAppCompleteClipboard
func voaAppCompleteClipboard(handle C.uintptr_t, id C.uint64_t, success C.int, units *C.uint16_t, length C.int) C.int {
	if length < 0 || length > 1<<20 || (length > 0 && units == nil) {
		return ok(host(handle).CompleteClipboard(uint64(id), false, ""))
	}
	s := unsafe.Slice((*uint16)(unsafe.Pointer(units)), int(length))
	for i := 0; i < len(s); i++ {
		if s[i] >= 0xd800 && s[i] <= 0xdbff {
			if i+1 >= len(s) || s[i+1] < 0xdc00 || s[i+1] > 0xdfff {
				return ok(host(handle).CompleteClipboard(uint64(id), false, ""))
			}
			i++
		} else if s[i] >= 0xdc00 && s[i] <= 0xdfff {
			return ok(host(handle).CompleteClipboard(uint64(id), false, ""))
		}
	}
	return ok(host(handle).CompleteClipboard(uint64(id), success != 0, string(utf16.Decode(s))))
}

//export voaAppAccessibilityState
func voaAppAccessibilityState(handle, env C.uintptr_t) C.uintptr_t {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	bytes := host(handle).AccessibilityWire()
	if len(bytes) == 0 {
		return 0
	}
	return C.voa_app_accessibility_bytes(env, (*C.uint8_t)(unsafe.Pointer(&bytes[0])), C.int(len(bytes)))
}

//export voaAppAccessibilityAction
func voaAppAccessibilityAction(handle C.uintptr_t, epoch, revision C.uint64_t, id, action C.int, progress C.float) C.int {
	if action < 0 || action > 3 {
		return 0
	}
	return ok(host(handle).AccessibilityAction(uint64(epoch), uint64(revision), int32(id), scene.AccessibleAction(action), float64(progress)))
}

//export voaAppAccessibilityFocusGained
func voaAppAccessibilityFocusGained(handle C.uintptr_t) {
	host(handle).NativeAccessibilityFocusGained()
}
