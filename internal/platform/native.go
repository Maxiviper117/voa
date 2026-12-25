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
	"github.com/Maxiviper117/voa/internal/platform/vulkan"
	"github.com/Maxiviper117/voa/internal/scene"
	"os"
	"runtime"
	"unsafe"
)

// Window owns its platform host and rendering resources on the calling OS thread.
type Window struct {
	state             *presentation
	host              windowHost
	hostErr           error
	dropPolicy        []scene.DropZone
	clipboardResults  []ControlInput
	closed            bool
	frameWake         *FrameWake
	cpuPresent        *cpuPresentation
	vulkan            *vulkan.Driver
	nativeCPUFallback bool
	metrics           DisplayMetrics
	metricsDirty      bool
	fixtureScale      float64
	logicalInput      bool
	cursor            *C.SDL_Cursor
	cursorShape       Cursor
	w                 *C.SDL_Window
	r                 *C.SDL_Renderer
	t                 *C.SDL_Texture
	surface           *C.cairo_surface_t
	c                 *C.cairo_t
	Width, Height     int
	accelerated       bool
}

const pixelFormat = 372645892

// Open opens a native window using the software rendering path.
func Open(title string, width, height int) (*Window, error) {
	return OpenBackend(title, width, height, false)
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

// Close releases the window and its native drawing resources.
func (n *Window) Close() {
	if n.closed {
		return
	}
	n.closed = true
	n.stopWatch()
	if n.frameWake != nil {
		n.frameWake.stop()
	}
	if n.vulkan != nil {
		n.vulkan.Close()
		n.vulkan = nil
	}
	if n.cpuPresent != nil {
		n.cpuPresent.target.close()
		n.cpuPresent = nil
	}
	if n.host == nil {
		if n.cursor != nil {
			C.voa_cursor_free(n.cursor)
			n.cursor = nil
		}
		C.voa_stop_text(n.w)
	}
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
	if n.host != nil {
		n.host.close()
		n.host = nil
	} else {
		C.SDL_Quit()
	}
	runtime.UnlockOSThread()
}

// RefreshRate returns the current display frequency in Hz or zero when unavailable.
func (n *Window) RefreshRate() int {
	if n.host != nil {
		return n.host.refresh()
	}
	return int(C.window_refresh(n.w))
}

// The caller holds the OS thread lock. Both host and target are transferred,
// including on error. The real native path never initializes SDL.
func pairNativeHost(h windowHost, target cpuSurface, policy Renderer) (*Window, *AtlasRenderer, error) {
	w := &Window{host: h, cpuPresent: &cpuPresentation{target: target}, state: &presentation{policy: policy}}
	m, ok := w.queryMetrics()
	if !ok {
		w.Close()
		return nil, nil, fmt.Errorf("native host metrics unavailable")
	}
	w.setMetrics(m)
	w.surface = C.cairo_image_surface_create(0, 1, 1)
	w.c = C.cairo_create(w.surface)
	a, err := NewAtlasRenderer(w)
	if err == nil {
		err = a.UseOwnCPU()
	}
	if err != nil {
		if a != nil {
			a.Close()
		}
		w.Close()
		return nil, nil, err
	}
	return w, a, nil
}

// Cursor is a platform-independent system pointer shape.
type Cursor uint8

const (
	// CursorDefault is the standard arrow.
	CursorDefault Cursor = iota
	// CursorText indicates text selection.
	CursorText
	// CursorWait indicates a blocked operation.
	CursorWait
	// CursorCrosshair indicates precision targeting.
	CursorCrosshair
	// CursorProgress indicates background work.
	CursorProgress
	// CursorNWSE indicates diagonal resize.
	CursorNWSE
	// CursorNESW indicates the opposite diagonal resize.
	CursorNESW
	// CursorHorizontal indicates horizontal resize.
	CursorHorizontal
	// CursorVertical indicates vertical resize.
	CursorVertical
	// CursorMove indicates a movable object.
	CursorMove
	// CursorForbidden indicates an unavailable action.
	CursorForbidden
	// CursorHand indicates an interactive link or control.
	CursorHand
)

// SetCursor selects a system cursor on the render owner thread.
func (n *Window) SetCursor(shape Cursor) error {
	if n.closed || shape > CursorHand {
		return fmt.Errorf("invalid cursor or closed window")
	}
	if n.host != nil {
		if !n.host.setCursor(shape) {
			return fmt.Errorf("native cursor unavailable")
		}
		return nil
	}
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
