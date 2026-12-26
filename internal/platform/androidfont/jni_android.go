//go:build android && cgo

package androidfont

/*
#cgo LDFLAGS: -llog
#include "jni_android.h"
#include <stdlib.h>
*/
import "C"
import (
	"fmt"
	"runtime"
	"unicode/utf16"
	"unsafe"
)

// Native is valid only during the originating Java callback on its locked
// thread. It stores no global JNI refs and never calls a detached JNIEnv.
type Native struct{ env, provider uintptr }

// FromCallback borrows the current JNI environment and local provider object.
func FromCallback(env, provider uintptr) *Native { return &Native{env, provider} }

func payload(p *C.uint8_t, n C.size_t) ([]byte, error) {
	if p == nil {
		return nil, fmt.Errorf("Android native font call failed")
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoBytes(unsafe.Pointer(p), C.int(n)), nil
}
func flag(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

// Shape uses UTF-16 JNI NewString, including valid surrogate pairs.
func (p *Native) Shape(r Request) (Run, error) {
	text, e := UTF16(r)
	if e != nil {
		return Run{}, e
	}
	family := utf16.Encode([]rune(r.Family))
	axes := utf16.Encode([]rune(r.Variations))
	ptr := func(s []uint16) *C.uint16_t {
		if len(s) == 0 {
			return nil
		}
		return (*C.uint16_t)(unsafe.Pointer(&s[0]))
	}
	var n C.size_t
	raw := C.voa_font_shape(C.uintptr_t(p.env), C.uintptr_t(p.provider),
		ptr(text), C.int(len(text)), C.float(r.Size), flag(r.Bold), flag(r.Mono),
		ptr(family), C.int(len(family)), ptr(axes), C.int(len(axes)), &n)
	runtime.KeepAlive(text)
	runtime.KeepAlive(family)
	runtime.KeepAlive(axes)
	b, e := payload(raw, n)
	if e != nil {
		return Run{}, fmt.Errorf("Android shaping family %q axes %q: %w", r.Family, r.Variations, e)
	}
	return decodeShapeResult(r, b)
}

// Raster calls Canvas.drawGlyphs for a single native alpha or color glyph.
func (p *Native) Raster(k MaskKey) (Mask, error) {
	var n C.size_t
	raw := C.voa_font_mask(C.uintptr_t(p.env), C.uintptr_t(p.provider), C.uint32_t(k.Face), C.uint32_t(k.Glyph), C.float(k.Size), C.int(k.Phase), C.uint32_t(k.Foreground), &n)
	b, e := payload(raw, n)
	if e != nil {
		return Mask{}, e
	}
	if len(b) < 16 || (u(b, 0)&colorFace != 0) != (k.Face&colorFace != 0) {
		return Mask{}, fmt.Errorf("native glyph format mismatch")
	}
	return DecodeMask(b)
}

var _ Provider = (*Native)(nil)
