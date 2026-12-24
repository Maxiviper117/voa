//go:build linux && cgo

package gpuraster

/*
#include <stdlib.h>
#include "gpu.h"
int voa_glyph_blend_upload(voa_gpu*,const void*,size_t,char*,int);
int voa_glyph_blend_render(voa_gpu*,const void*,size_t,char*,int);
*/
import "C"
import (
	_ "embed" // Embed the color-conformance compute shader.
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

//go:embed glyph_blend.comp
var glyphBlendSource string

// GlyphColorGPU owns a persistent headless compute color-conformance target.
// The creating goroutine must own all operations through Close.
type GlyphColorGPU struct {
	handle   *C.voa_gpu
	w, h     int
	valid    bool
	Renderer string
}

// OpenGlyphColorGPU initializes a color-correct opaque sRGB compute target
// and uploads the immutable transfer lookup once.
func OpenGlyphColorGPU(w, h int) (*GlyphColorGPU, error) {
	if w <= 0 || h <= 0 || w > 16384 || h > 16384 {
		return nil, fmt.Errorf("invalid glyph color target dimensions")
	}
	runtime.LockOSThread()
	src := C.CString(glyphBlendSource)
	defer C.free(unsafe.Pointer(src))
	var msg [4096]C.char
	g := C.voa_gpu_open(C.int(w), C.int(h), 1, nil, nil, src, &msg[0], C.int(len(msg)))
	if g == nil {
		runtime.UnlockOSThread()
		reason := C.GoString(&msg[0])
		if strings.HasPrefix(reason, "shader ") {
			return nil, fmt.Errorf("glyph color GPU setup: %s", reason)
		}
		return nil, fmt.Errorf("%w: %s", ErrUnavailable, reason)
	}
	dec, enc := ownraster.GlyphLUT()
	table := make([]uint32, 256+65536)
	for i, x := range dec {
		table[i] = uint32(x)
	}
	for i, x := range enc {
		table[256+i] = uint32(x)
	}
	if C.voa_glyph_blend_upload(g, ptr(table), byteLen(table), &msg[0], C.int(len(msg))) == 0 {
		C.voa_gpu_close(g)
		runtime.UnlockOSThread()
		return nil, fmt.Errorf("glyph transfer upload: %s", C.GoString(&msg[0]))
	}
	return &GlyphColorGPU{handle: g, w: w, h: h, Renderer: C.GoString(C.voa_gpu_renderer(g))}, nil
}
func (g *GlyphColorGPU) owner() bool {
	return g != nil && g.handle != nil && C.voa_gpu_owner(g.handle) != 0
}

// Render composites one sample per output pixel, fences completion, and keeps
// the result on the GPU. Inputs are explicit diagnostic pixels, not a scene
// renderer, and readback is a separate operation.
func (g *GlyphColorGPU) Render(samples []GlyphBlendSample) error {
	if !g.owner() {
		return fmt.Errorf("glyph color GPU not on owning thread")
	}
	g.valid = false
	if len(samples) != g.w*g.h {
		return fmt.Errorf("glyph color sample length mismatch")
	}
	var msg [4096]C.char
	if C.voa_glyph_blend_render(g.handle, ptr(samples), byteLen(samples), &msg[0], C.int(len(msg))) == 0 {
		return fmt.Errorf("glyph color render: %s", C.GoString(&msg[0]))
	}
	g.valid = true
	return nil
}

// Readback is a diagnostic copy of the successfully rendered device texture.
func (g *GlyphColorGPU) Readback(dst []uint32) error {
	if !g.owner() || !g.valid || len(dst) != g.w*g.h {
		return fmt.Errorf("glyph color readback unavailable")
	}
	var msg [4096]C.char
	if C.voa_gpu_read(g.handle, (*C.uint32_t)(ptr(dst)), C.size_t(len(dst)), &msg[0], C.int(len(msg))) == 0 {
		return fmt.Errorf("glyph color readback: %s", C.GoString(&msg[0]))
	}
	return nil
}

// Close releases all GL resources and unlocks the owning OS thread.
func (g *GlyphColorGPU) Close() error {
	if g == nil || g.handle == nil {
		return nil
	}
	if !g.owner() {
		return fmt.Errorf("glyph color GPU not on owning thread")
	}
	C.voa_gpu_close(g.handle)
	g.handle = nil
	g.valid = false
	runtime.UnlockOSThread()
	return nil
}
