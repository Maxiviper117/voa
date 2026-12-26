//go:build !android && legacysdl && !nativeonly && (linux || (windows && amd64)) && !sdl3gpu

package platform

/*
#include "native.h"
// Stable SDL2 public surface structure prefixes, deliberately no Render API.
typedef struct {
 uint32_t format; void *palette;
 uint8_t bits,bytes,pad[2];
 uint32_t rmask,gmask,bmask,amask;
} OwnPixelFormat;
typedef struct {uint32_t flags; OwnPixelFormat *format; int w,h,pitch; void *pixels;} OwnSDLSurface;
OwnSDLSurface *SDL_GetWindowSurface(SDL_Window*);
int SDL_LockSurface(OwnSDLSurface*);
void SDL_UnlockSurface(OwnSDLSurface*);
int SDL_UpdateWindowSurfaceRects(SDL_Window*,const NativeRect*,int);
*/
import "C"
import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/ownraster"
	"image"
	"unsafe"
)

// OwnWindowSurface is an experimental direct software presentation target.
// It never creates an SDL renderer. Creation/destruction stays on the font
// window's locked render thread.
type OwnWindowSurface struct {
	win        *C.SDL_Window
	last       unsafe.Pointer
	rects      []C.NativeRect
	borrowed   ownraster.Surface
	fullDamage [1]image.Rectangle
}

// OpenOwnWindowSurface opens an experimental software framebuffer window.
func OpenOwnWindowSurface(w, h int) (*OwnWindowSurface, error) {
	title := C.CString("Voa own direct framebuffer")
	defer C.free(unsafe.Pointer(title))
	n := C.voa_window(title, C.int(w), C.int(h))
	if n == nil {
		return nil, sdlError("own surface window")
	}
	return &OwnWindowSurface{win: n}, nil
}

// Close releases the native software window.
func (n *OwnWindowSurface) Close() {
	if n.win != nil {
		C.SDL_DestroyWindow(n.win)
		n.win = nil
	}
}

// Present copies dirty pixels to the native surface, refreshing all pixels when its storage changes.
func (n *OwnWindowSurface) Present(s *ownraster.Surface, damage []image.Rectangle) (int, error) {
	surface := C.SDL_GetWindowSurface(n.win)
	if surface == nil {
		return 0, sdlError("window surface")
	}
	f := surface.format
	if int(surface.w) != s.W || int(surface.h) != s.H || f.bytes != 4 || f.rmask != 0xff0000 || f.gmask != 0xff00 || f.bmask != 0xff {
		return 0, fmt.Errorf("unsupported native framebuffer format or size")
	}
	if C.SDL_LockSurface(surface) != 0 {
		return 0, sdlError("lock framebuffer")
	}
	pixels := surface.pixels
	full := image.Rect(0, 0, s.W, s.H)
	if pixels != n.last {
		damage = []image.Rectangle{full}
	}
	n.rects = n.rects[:0]
	copied := 0
	for _, r := range damage {
		r = r.Intersect(full)
		if r.Empty() {
			continue
		}
		n.rects = append(n.rects, C.NativeRect{x: C.int(r.Min.X), y: C.int(r.Min.Y), w: C.int(r.Dx()), h: C.int(r.Dy())})
		if r.Min.X == 0 && r.Max.X == s.W && int(surface.pitch) == s.W*4 {
			C.memcpy(unsafe.Add(pixels, r.Min.Y*s.W*4), unsafe.Pointer(&s.Pixels[r.Min.Y*s.W]), C.size_t(r.Dy()*s.W*4))
		} else {
			for y := r.Min.Y; y < r.Max.Y; y++ {
				C.memcpy(unsafe.Add(pixels, y*int(surface.pitch)+r.Min.X*4), unsafe.Pointer(&s.Pixels[y*s.W+r.Min.X]), C.size_t(r.Dx()*4))
			}
		}
		copied += r.Dx() * r.Dy() * 4
	}
	n.last = pixels
	C.SDL_UnlockSurface(surface)
	if len(n.rects) > 0 && C.SDL_UpdateWindowSurfaceRects(n.win, &n.rects[0], C.int(len(n.rects))) != 0 {
		n.last = nil
		return copied, sdlError("update native surface")
	}
	return copied, nil
}

// Verify compares the RGB channels of the actual SDL surface with the frame.
func (n *OwnWindowSurface) Verify(s *ownraster.Surface) error {
	surface := C.SDL_GetWindowSurface(n.win)
	if surface == nil {
		return sdlError("get surface")
	}
	if C.SDL_LockSurface(surface) != 0 {
		return sdlError("lock surface")
	}
	defer C.SDL_UnlockSurface(surface)
	for y := 0; y < s.H; y++ {
		row := unsafe.Slice((*uint32)(unsafe.Add(surface.pixels, y*int(surface.pitch))), s.W)
		for x, p := range row {
			if p&0xffffff != s.Pixels[y*s.W+x]&0xffffff {
				return fmt.Errorf("surface pixel mismatch %d,%d", x, y)
			}
		}
	}
	return nil
}

// Render borrows the native surface only for the duration of paint. The callback
// receives a tightly packed opaque RGB buffer and a full-refresh requirement
// whenever backing identity changes. It must not retain the borrowed pixels.
func (n *OwnWindowSurface) Render(w, h int, paint func(*ownraster.Surface, bool) ([]image.Rectangle, error)) (int, error) {
	surface := C.SDL_GetWindowSurface(n.win)
	if surface == nil {
		return 0, sdlError("get native surface")
	}
	f := surface.format
	if int(surface.w) != w || int(surface.h) != h || int(surface.pitch) != 4*w || f.bytes != 4 || f.rmask != 0xff0000 || f.gmask != 0xff00 || f.bmask != 0xff {
		return 0, fmt.Errorf("unsupported native surface geometry")
	}
	if C.SDL_LockSurface(surface) != 0 {
		return 0, sdlError("lock native surface")
	}
	pixels := surface.pixels
	full := pixels != n.last
	n.borrowed = ownraster.Surface{W: w, H: h, Pixels: unsafe.Slice((*uint32)(pixels), w*h)}
	damage, e := paint(&n.borrowed, full)
	n.borrowed.Pixels = nil
	C.SDL_UnlockSurface(surface)
	if e != nil {
		n.last = nil
		return 0, e
	}
	// If a different backing buffer was returned, the complete image was rebuilt.
	if full {
		n.fullDamage[0] = image.Rect(0, 0, w, h)
		damage = n.fullDamage[:]
	}
	n.rects = n.rects[:0]
	count := 0
	for _, r := range damage {
		r = r.Intersect(image.Rect(0, 0, w, h))
		if r.Empty() {
			continue
		}
		n.rects = append(n.rects, C.NativeRect{x: C.int(r.Min.X), y: C.int(r.Min.Y), w: C.int(r.Dx()), h: C.int(r.Dy())})
		count += r.Dx() * r.Dy()
	}
	if len(n.rects) > 0 && C.SDL_UpdateWindowSurfaceRects(n.win, &n.rects[0], C.int(len(n.rects))) != 0 {
		n.last = nil
		return 0, sdlError("present native surface")
	}
	n.last = pixels
	return count, e
}
