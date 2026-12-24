//go:build linux || (windows && amd64)

package platform

/*
#cgo !sdl3gpu LDFLAGS: -lSDL2
#cgo sdl3gpu CFLAGS: -DVOA_SDL3_GPU
#cgo windows,sdl3gpu LDFLAGS: -lSDL3
#cgo linux,sdl3gpu pkg-config: sdl3
#cgo LDFLAGS: -lcairo -lharfbuzz -lrsvg-2 -lgobject-2.0 -lm
#cgo windows LDFLAGS: -lfontconfig
#include "native.h"
*/
import "C"
import (
	"fmt"
	"runtime"
	"unsafe"
)

// Window owns the SDL window and rendering resources on the calling OS thread.
type Window struct {
	state         *presentation
	frameWake     *FrameWake
	metrics       DisplayMetrics
	metricsDirty  bool
	fixtureScale  float64
	logicalInput  bool
	w             *C.SDL_Window
	r             *C.SDL_Renderer
	t             *C.SDL_Texture
	surface       *C.cairo_surface_t
	c             *C.cairo_t
	Width, Height int
	accelerated   bool
}

const pixelFormat = 372645892

// Open opens a native window using the software rendering path.
func Open(title string, width, height int) (*Window, error) {
	return OpenBackend(title, width, height, false)
}

// OpenBackend locks the calling goroutine to its OS thread and requests the selected renderer.
func OpenBackend(title string, width, height int, accelerated bool) (*Window, error) {
	runtime.LockOSThread()
	if C.voa_init() != 0 {
		runtime.UnlockOSThread()
		return nil, sdlError("init")
	}
	n := &Window{Width: width, Height: height, accelerated: accelerated}
	name := C.CString(title)
	defer C.free(unsafe.Pointer(name))
	n.w = C.voa_window(name, C.int(width), C.int(height))
	if n.w == nil {
		err := sdlError("window")
		n.Close()
		return nil, err
	}
	var accel C.int
	if accelerated {
		accel = 1
	}
	n.r = C.voa_renderer(n.w, accel)
	if n.r == nil {
		err := sdlError("renderer")
		n.Close()
		return nil, err
	}
	// Allocate the framebuffer at actual drawable size, never native event
	// units. Honor the requested logical startup size once, then let the
	// OS own subsequent monitor moves and resize decisions.
	if m, ok := n.queryMetrics(); ok {
		if nw, nh := m.NativeSizeForLogical(width, height); nw != m.NativeWidth || nh != m.NativeHeight {
			C.SDL_SetWindowSize(n.w, C.int(nw), C.int(nh))
			C.SDL_PumpEvents()
			if next, valid := n.queryMetrics(); valid {
				m = next
			}
		}
		n.setMetrics(m)
	} else {
		n.setMetrics(NewDisplayMetrics(width, height, width, height, 1))
	}
	width, height = n.Width, n.Height
	n.t = C.SDL_CreateTexture(n.r, pixelFormat, 1, C.int(width), C.int(height))
	if n.t == nil {
		err := sdlError("texture")
		n.Close()
		return nil, err
	}
	n.surface = C.cairo_image_surface_create(0, C.int(width), C.int(height))
	n.c = C.cairo_create(n.surface)
	C.voa_start_text(n.w)
	return n, nil
}
func sdlError(s string) error {
	return renderError{fmt.Errorf("SDL %s: %s", s, C.GoString(C.SDL_GetError()))}
}

// Close releases the window and its native drawing resources.
func (n *Window) Close() {
	n.stopWatch()
	C.voa_stop_text(n.w)
	if n.c != nil {
		C.cairo_destroy(n.c)
	}
	if n.surface != nil {
		C.cairo_surface_destroy(n.surface)
	}
	if n.t != nil {
		C.SDL_DestroyTexture(n.t)
	}
	if n.r != nil {
		C.SDL_DestroyRenderer(n.r)
	}
	if n.w != nil {
		C.SDL_DestroyWindow(n.w)
	}
	C.SDL_Quit()
	runtime.UnlockOSThread()
}

// RefreshRate returns the current display frequency in Hz or zero when unavailable.
func (n *Window) RefreshRate() int { return int(C.window_refresh(n.w)) }
