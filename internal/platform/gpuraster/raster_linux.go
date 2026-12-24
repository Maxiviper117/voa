//go:build linux && cgo

package gpuraster

/*
#cgo LDFLAGS: -ldl -lpthread
#include <stdlib.h>
#include "gpu.h"
*/
import "C"
import (
	_ "embed" // Embed GLSL shader sources in the probe binary.
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

//go:embed flatten.comp
var flattenSource string

//go:embed raster.comp
var rasterSource string

//go:embed raster_scalar.comp
var scalarRasterSource string

//go:embed raster_cooperative.comp
var cooperativeRasterSource string

//go:embed rows.comp
var rowsSource string

//go:embed raster_binned_samples.comp
var binnedSampleSource string

// GPU owns a headless compute context on the calling goroutine's OS thread.
// All operations, including Close, must run on that goroutine. GPU is not
// reentrant; it is a native backend probe, not a replacement for SDL windowing.
type GPU struct {
	handle            *C.voa_gpu
	w, h              int
	packed            scene
	valid             bool
	Renderer, Version string
}

// Open creates a desktop OpenGL 4.3 compute context and locks the owner
// goroutine to its OS thread until Close. maxEdges limits adaptive subdivision
// for each shape; exceeding it invalidates the frame instead of silently truncating.
func Open(w, h, maxEdges int) (*GPU, error) {
	return openRaster(w, h, maxEdges, rowsSource, rasterSource)
}

func openRaster(w, h, maxEdges int, rowSource, source string) (*GPU, error) {
	if w <= 0 || h <= 0 || w > 16384 || h > 16384 || maxEdges <= 0 || maxEdges > 65536 {
		return nil, fmt.Errorf("invalid GPU dimensions or edge budget")
	}
	runtime.LockOSThread()
	flat, rows, rast := C.CString(flattenSource), C.CString(rowSource), C.CString(source)
	defer C.free(unsafe.Pointer(flat))
	defer C.free(unsafe.Pointer(rows))
	defer C.free(unsafe.Pointer(rast))
	var err [4096]C.char
	g := C.voa_gpu_open(C.int(w), C.int(h), C.int(maxEdges), flat, rows, rast, &err[0], C.int(len(err)))
	if g == nil {
		runtime.UnlockOSThread()
		reason := C.GoString(&err[0])
		if strings.HasPrefix(reason, "shader ") {
			return nil, fmt.Errorf("GPU setup: %s", reason)
		}
		return nil, fmt.Errorf("%w: %s", ErrUnavailable, reason)
	}
	return &GPU{handle: g, w: w, h: h, Renderer: C.GoString(C.voa_gpu_renderer(g)), Version: C.GoString(C.voa_gpu_version(g))}, nil
}

func ptr[T any](s []T) unsafe.Pointer {
	if len(s) == 0 {
		return nil
	}
	return unsafe.Pointer(&s[0])
}
func byteLen[T any](s []T) C.size_t { var v T; return C.size_t(len(s)) * C.size_t(unsafe.Sizeof(v)) }

func (g *GPU) owner() bool { return g != nil && g.handle != nil && C.voa_gpu_owner(g.handle) != 0 }

// Render runs adaptive flattening and paint entirely in compute shaders.
// The call fences completion and validates the overflow status. Pixel readback
// is separate; a successful output remains on the device.
func (g *GPU) Render(ops []ownraster.CurveDraw, bg uint32) (Stats, error) {
	if !g.owner() {
		return Stats{}, fmt.Errorf("GPU unavailable on calling OS thread")
	}
	g.valid = false
	stats, err := pack(&g.packed, g.w, g.h, ops)
	if err != nil {
		return Stats{}, err
	}
	p := &g.packed
	var msg [4096]C.char
	ok := C.voa_gpu_render(g.handle, ptr(p.commands), byteLen(p.commands),
		(*C.uint32_t)(ptr(p.draws)), byteLen(p.draws), (*C.uint32_t)(ptr(p.tiles)), byteLen(p.tiles),
		(*C.uint32_t)(ptr(p.indices)), byteLen(p.indices), C.uint(len(p.draws)), C.uint(p.rowCount), C.uint(p.maxRows), C.uint(bg), &msg[0], C.int(len(msg)))
	if ok == 0 {
		return Stats{}, fmt.Errorf("GPU render: %s", C.GoString(&msg[0]))
	}
	g.valid = true
	return stats, nil
}

// Texture returns the R32UI texture name on the current owner context, or zero
// before a successful frame. Presentation must stay in the same share group.
func (g *GPU) Texture() uint32 {
	if !g.owner() || !g.valid {
		return 0
	}
	return uint32(C.voa_gpu_texture(g.handle))
}

// Readback copies the valid texture into opaque ARGB pixels for diagnostics.
func (g *GPU) Readback(dst []uint32) error {
	if !g.owner() || !g.valid {
		return fmt.Errorf("GPU has no valid frame")
	}
	if len(dst) != g.w*g.h {
		return fmt.Errorf("GPU readback size mismatch")
	}
	var msg [4096]C.char
	if C.voa_gpu_read(g.handle, (*C.uint32_t)(ptr(dst)), C.size_t(len(dst)), &msg[0], C.int(len(msg))) == 0 {
		return fmt.Errorf("GPU readback: %s", C.GoString(&msg[0]))
	}
	return nil
}

// Close releases native resources and the thread lock. Closing twice is safe.
func (g *GPU) Close() error {
	if g == nil || g.handle == nil {
		return nil
	}
	if !g.owner() {
		return fmt.Errorf("GPU close requires owning OS thread")
	}
	C.voa_gpu_close(g.handle)
	g.handle = nil
	g.valid = false
	runtime.UnlockOSThread()
	return nil
}
