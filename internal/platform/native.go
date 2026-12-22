//go:build linux || (windows && amd64)

package platform

/*
#cgo LDFLAGS: -lSDL2 -lcairo -lharfbuzz -lrsvg-2 -lgobject-2.0 -lm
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
	w             *C.SDL_Window
	r             *C.SDL_Renderer
	t             *C.SDL_Texture
	surface       *C.cairo_surface_t
	c             *C.cairo_t
	Width, Height int
}

const pixelFormat = 372645892

// Open opens a native window using the software rendering path.
func Open(title string, width, height int) (*Window, error) {
	return OpenBackend(title, width, height, false)
}

// OpenBackend locks the calling goroutine to its OS thread and requests the selected renderer.
func OpenBackend(title string, width, height int, accelerated bool) (*Window, error) {
	runtime.LockOSThread()
	if C.SDL_Init(0x20) != 0 {
		runtime.UnlockOSThread()
		return nil, sdlError("init")
	}
	n := &Window{Width: width, Height: height}
	name := C.CString(title)
	defer C.free(unsafe.Pointer(name))
	n.w = C.SDL_CreateWindow(name, 0x2fff0000, 0x2fff0000, C.int(width), C.int(height), 4|32)
	if n.w == nil {
		err := sdlError("window")
		n.Close()
		return nil, err
	}
	flags := C.uint32_t(1)
	if accelerated {
		flags = 2
	}
	n.r = C.SDL_CreateRenderer(n.w, -1, flags)
	if n.r == nil {
		err := sdlError("renderer")
		n.Close()
		return nil, err
	}
	n.t = C.SDL_CreateTexture(n.r, pixelFormat, 1, C.int(width), C.int(height))
	if n.t == nil {
		err := sdlError("texture")
		n.Close()
		return nil, err
	}
	n.surface = C.cairo_image_surface_create(0, C.int(width), C.int(height))
	n.c = C.cairo_create(n.surface)
	C.SDL_StartTextInput()
	return n, nil
}
func sdlError(s string) error { return fmt.Errorf("SDL %s: %s", s, C.GoString(C.SDL_GetError())) }

// Close releases the window and its native drawing resources.
func (n *Window) Close() {
	C.SDL_StopTextInput()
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
