//go:build android && cgo

package androidsurface

/*
#cgo LDFLAGS: -landroid
#include "native_android.h"
*/
import "C"
import (
	"fmt"
	"image"
	"runtime"
	"unsafe"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/cpupresent"
)

// NativeWindow wraps a real ANativeWindow reference. Each lease is separately
// acquired/released by Owner; Go never holds a native Java object reference.
type NativeWindow struct{ handle uintptr }

// FromSurface is called on the attached JNI callback thread. env and surface
// are the current JNIEnv* and android.view.Surface jobject. The resulting
// acquired reference must be consumed by Owner.Attach or Release.
func FromSurface(env, surface uintptr) (*NativeWindow, error) {
	handle := uintptr(C.voa_android_from_surface(C.uintptr_t(env), C.uintptr_t(surface)))
	if handle == 0 {
		return nil, fmt.Errorf("ANativeWindow_fromSurface failed")
	}
	return &NativeWindow{handle}, nil
}

// RetainWindow takes an acquired reference to a borrowed ANativeWindow from
// NativeActivity or another native callback. Only a live handle may be passed.
func RetainWindow(handle uintptr) (*NativeWindow, error) {
	if handle == 0 {
		return nil, fmt.Errorf("nil ANativeWindow")
	}
	C.voa_android_acquire(C.uintptr_t(handle))
	return &NativeWindow{handle}, nil
}

// Retain acquires one independent native lease.
func (w *NativeWindow) Retain() { C.voa_android_acquire(C.uintptr_t(w.handle)) }

// Release drops precisely one native lease.
func (w *NativeWindow) Release() { C.voa_android_release(C.uintptr_t(w.handle)) }

// Submit locks the real Android drawable, redraws the compositor's expanded
// dirty region with opaque RGBA/RGBX pixels, and unlocks/posts. Android may
// block while waiting for buffers; call only on the render owner, not the UI
// callback thread. No Go pixel pointer is retained by native code.
func (w *NativeWindow) Submit(s *ownraster.Surface, rects []image.Rectangle) (int, error) {
	if s == nil || !cpupresent.ValidDimensions(s.W, s.H) || len(s.Pixels) != s.W*s.H || len(rects) == 0 {
		return 0, fmt.Errorf("invalid Android CPU frame")
	}
	bounds := image.Rect(0, 0, s.W, s.H)
	var dirty image.Rectangle
	for _, r := range rects {
		if r.Empty() || !r.In(bounds) {
			return 0, fmt.Errorf("invalid Android damage")
		}
		dirty = dirty.Union(r)
	}
	var copied C.int
	status := C.voa_android_present(C.uintptr_t(w.handle), (*C.uint32_t)(unsafe.Pointer(&s.Pixels[0])), C.int(s.W), C.int(s.H), C.int(dirty.Min.X), C.int(dirty.Min.Y), C.int(dirty.Max.X), C.int(dirty.Max.Y), &copied)
	runtime.KeepAlive(s)
	switch status {
	case C.VOA_ANDROID_OK:
		return int(copied), nil
	case C.VOA_ANDROID_DEFERRED:
		return 0, cpupresent.ErrDeferred
	case C.VOA_ANDROID_POST_FAILED:
		return 0, fmt.Errorf("ANativeWindow_unlockAndPost failed")
	default:
		return 0, fmt.Errorf("invalid Android RGBA/RGBX drawable or damage")
	}
}

var _ Drawable = (*NativeWindow)(nil)
