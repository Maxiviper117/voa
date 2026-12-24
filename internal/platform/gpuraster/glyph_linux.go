//go:build linux && cgo

package gpuraster

/*
#include <stdlib.h>
#include "gpu.h"
*/
import "C"
import (
	_ "embed" // Embed the glyph shader source in the probe binary.
	"fmt"
	"github.com/Maxiviper117/voa/internal/ownraster"
	"runtime"
	"strings"
	"unsafe"
)

//go:embed glyph.comp
var glyphSource string

//go:embed glyph_naive.comp
var glyphNaiveSource string

//go:embed glyph_classified.comp
var glyphClassifiedSource string

//go:embed glyph_scanline_unshared.comp
var glyphUnsharedSource string

// GlyphGPU owns a persistent outline/band cache and device texture in a
// native GL compute context. All operations stay on the creating goroutine.
type GlyphGPU struct {
	handle            *C.voa_gpu
	cache             *GlyphCache
	w, h              int
	frame             glyphFrame
	valid             bool
	linearReady       bool
	Renderer, Version string
}

// OpenGlyphGPU uploads an immutable outline cache once and creates reusable
// instance/tiles buffers. No rasterized glyph images are uploaded.
func OpenGlyphGPU(w, h int, cache *GlyphCache) (*GlyphGPU, error) {
	return OpenGlyphGPUWithKernel(w, h, cache, GlyphScanline)
}

// OpenGlyphGPUWithKernel enables exact analytical variants for physical
// device profiling without changing the atlas or shader blend semantics.
func OpenGlyphGPUWithKernel(w, h int, cache *GlyphCache, kernel GlyphKernel) (*GlyphGPU, error) {
	switch kernel {
	case GlyphScanline:
		return openGlyphSource(w, h, cache, glyphUnsharedSource)
	case GlyphSharedScanline:
		return openGlyphSource(w, h, cache, glyphSource)
	case GlyphClassified:
		return openGlyphSource(w, h, cache, glyphClassifiedSource)
	case GlyphNaive:
		return openGlyphSource(w, h, cache, glyphNaiveSource)
	default:
		return nil, fmt.Errorf("invalid glyph coverage kernel")
	}
}
func openGlyphSource(w, h int, cache *GlyphCache, source string) (*GlyphGPU, error) {
	if w <= 0 || h <= 0 || w > 16384 || h > 16384 || cache == nil {
		return nil, fmt.Errorf("invalid glyph GPU configuration")
	}
	runtime.LockOSThread()
	src := C.CString(source)
	defer C.free(unsafe.Pointer(src))
	var msg [4096]C.char
	g := C.voa_gpu_open(C.int(w), C.int(h), 1, nil, nil, src, &msg[0], C.int(len(msg)))
	if g == nil {
		runtime.UnlockOSThread()
		reason := C.GoString(&msg[0])
		if strings.HasPrefix(reason, "shader ") {
			return nil, fmt.Errorf("glyph GPU setup: %s", reason)
		}
		return nil, fmt.Errorf("%w: %s", ErrUnavailable, reason)
	}
	if C.voa_glyph_upload(g, ptr(cache.curves), byteLen(cache.curves), ptr(cache.glyphs), byteLen(cache.glyphs), ptr(cache.bands), byteLen(cache.bands), ptr(cache.indices), byteLen(cache.indices), &msg[0], C.int(len(msg))) == 0 {
		C.voa_gpu_close(g)
		runtime.UnlockOSThread()
		return nil, fmt.Errorf("glyph cache upload: %s", C.GoString(&msg[0]))
	}
	dummy := uint32(0)
	if C.voa_glyph_lut_upload(g, unsafe.Pointer(&dummy), 4, &msg[0], C.int(len(msg))) == 0 {
		C.voa_gpu_close(g)
		runtime.UnlockOSThread()
		return nil, fmt.Errorf("glyph dummy LUT upload: %s", C.GoString(&msg[0]))
	}
	return &GlyphGPU{handle: g, cache: cache, w: w, h: h, Renderer: C.GoString(C.voa_gpu_renderer(g)), Version: C.GoString(C.voa_gpu_version(g))}, nil
}
func (g *GlyphGPU) owner() bool { return g != nil && g.handle != nil && C.voa_gpu_owner(g.handle) != 0 }

// Render evaluates cached quadratic curves directly at 8x8 device sample
// centers. All scaling/rotation is done by inverse transformation in the shader.
func (g *GlyphGPU) Render(draws []GlyphDraw, background uint32) (GlyphStats, error) {
	return g.render(draws, background, false)
}

// RenderLinear uses the same exact samples and painter ordering, composited
// using Voa's Q16 linear-light glyph color transform. The LUT is persistent.
func (g *GlyphGPU) RenderLinear(draws []GlyphDraw, background uint32) (GlyphStats, error) {
	return g.render(draws, background, true)
}
func (g *GlyphGPU) render(draws []GlyphDraw, background uint32, linear bool) (GlyphStats, error) {
	if !g.owner() {
		return GlyphStats{}, fmt.Errorf("glyph GPU context unavailable")
	}
	g.valid = false
	stats, e := g.cache.packFrame(&g.frame, g.w, g.h, draws)
	if e != nil {
		return GlyphStats{}, e
	}
	f := &g.frame
	var msg [4096]C.char
	mode := C.uint(0)
	if linear {
		mode = 1
		if !g.linearReady {
			dec, enc := ownraster.GlyphLUT()
			table := make([]uint32, len(dec)+len(enc))
			for i, v := range dec {
				table[i] = uint32(v)
			}
			for i, v := range enc {
				table[len(dec)+i] = uint32(v)
			}
			if C.voa_glyph_lut_upload(g.handle, ptr(table), byteLen(table), &msg[0], C.int(len(msg))) == 0 {
				return GlyphStats{}, fmt.Errorf("glyph linear LUT: %s", C.GoString(&msg[0]))
			}
			g.linearReady = true
		}
		stats.BlendLUTBytes = (256 + 65536) * 4
	}
	if C.voa_glyph_render(g.handle, ptr(f.instances), byteLen(f.instances), ptr(f.tiles), byteLen(f.tiles), ptr(f.references), byteLen(f.references), C.uint(background), mode, &msg[0], C.int(len(msg))) == 0 {
		return GlyphStats{}, fmt.Errorf("glyph frame: %s", C.GoString(&msg[0]))
	}
	g.valid = true
	return stats, nil
}

// Texture returns the valid device texture name in the owner context.
func (g *GlyphGPU) Texture() uint32 {
	if !g.owner() || !g.valid {
		return 0
	}
	return uint32(C.voa_gpu_texture(g.handle))
}

// Readback fetches a successful texture solely for diagnostics.
func (g *GlyphGPU) Readback(dst []uint32) error {
	if !g.owner() || !g.valid || len(dst) != g.w*g.h {
		return fmt.Errorf("glyph readback unavailable")
	}
	var msg [4096]C.char
	if C.voa_gpu_read(g.handle, (*C.uint32_t)(ptr(dst)), C.size_t(len(dst)), &msg[0], C.int(len(msg))) == 0 {
		return fmt.Errorf("glyph readback: %s", C.GoString(&msg[0]))
	}
	return nil
}

// Close releases the owner context and thread lock.
func (g *GlyphGPU) Close() error {
	if g == nil || g.handle == nil {
		return nil
	}
	if !g.owner() {
		return fmt.Errorf("glyph GPU close requires owning thread")
	}
	C.voa_gpu_close(g.handle)
	g.handle = nil
	g.valid = false
	runtime.UnlockOSThread()
	return nil
}
