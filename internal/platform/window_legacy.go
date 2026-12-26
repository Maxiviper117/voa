//go:build !android && !nativeonly && (legacysdl || sdl3gpu) && (linux || (windows && amd64))

package platform

/*
#cgo !sdl3gpu LDFLAGS: -lSDL2
#cgo sdl3gpu CFLAGS: -DVOA_SDL3_GPU
#cgo windows,sdl3gpu LDFLAGS: -lSDL3
#cgo linux,sdl3gpu pkg-config: sdl3
#include "native.h"
#include "cpu_surface.h"
*/
import "C"
import (
	"fmt"
	"os"
	"runtime"
	"unsafe"
)

type legacyWindow struct {
	cursor      *C.SDL_Cursor
	cursorShape Cursor
	w           *C.SDL_Window
	r           *C.SDL_Renderer
	t           *C.SDL_Texture
}

// OpenBackend locks the calling goroutine to its OS thread and requests the selected renderer.
func OpenBackend(title string, width, height int, accelerated bool) (*Window, error) {
	return openBackend(title, width, height, accelerated, nil)
}

// Only the production own-CPU renderer may open without an SDL renderer.
func openBackend(title string, width, height int, accelerated bool, openNative func(unsafe.Pointer) cpuSurface) (*Window, error) {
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
	if openNative != nil && !accelerated {
		mode := os.Getenv("VOA_CPU_PRESENT")
		if mode != "" && mode != "auto" && mode != "sdl" && mode != "native" {
			n.Close()
			return nil, fmt.Errorf("invalid VOA_CPU_PRESENT %q", mode)
		}
		// Both native backends are selectable; keep the existing default
		// until real desktop acceptance. Auto probes with SDL fallback.
		tryNative := mode == "native" || mode == "auto"
		if tryNative {
			if target := openNative(unsafe.Pointer(n.w)); target != nil {
				n.cpuPresent = &cpuPresentation{target: target}
				n.nativeCPUFallback = mode == "auto"
			} else if mode == "native" {
				n.Close()
				return nil, fmt.Errorf("native CPU presentation unavailable")
			}
		}
	}
	if n.cpuPresent == nil {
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
	if n.cpuPresent == nil {
		n.t = C.SDL_CreateTexture(n.r, pixelFormat, 1, C.int(width), C.int(height))
		if n.t == nil {
			err := sdlError("texture")
			n.Close()
			return nil, err
		}
	}
	// Native presentation uses Cairo only as a font context. No second full framebuffer.
	if n.cpuPresent != nil {
		width, height = 1, 1
	}
	n.surface = C.cairo_image_surface_create(0, C.int(width), C.int(height))
	n.c = C.cairo_create(n.surface)
	C.voa_start_text(n.w)
	return n, nil
}
func sdlError(s string) error {
	return renderError{fmt.Errorf("SDL %s: %s", s, C.GoString(C.SDL_GetError()))}
}

func (n *Window) stopLegacyText() {
	{
		if n.cursor != nil {
			C.voa_cursor_free(n.cursor)
			n.cursor = nil
		}
		C.voa_stop_text(n.w)
	}
}
func (n *Window) closeLegacyWindow() {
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
}
func (n *Window) legacyRefreshRate() int { return int(C.window_refresh(n.w)) }
func (n *Window) setLegacyCursor(shape Cursor) error {
	if shape == n.cursorShape {
		return nil
	}
	next := C.voa_cursor(C.int(shape))
	if next == nil {
		return sdlError("system cursor")
	}
	if n.cursor != nil {
		C.voa_cursor_free(n.cursor)
	}
	n.cursor = next
	n.cursorShape = shape
	return nil
}

func openNativeCPUSurface(window unsafe.Pointer) cpuSurface {
	h := C.voa_cpu_open(window)
	if h == nil {
		return nil
	}
	return &nativeCPUSurface{handle: h}
}
