//go:build !android && !nativeonly && (legacysdl || sdl3gpu) && (linux || (windows && amd64))

package platform

/*
#include "native.h"
*/
import "C"

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"image"
	"time"
	"unsafe"
)

// legacyAtlas owns the optional SDL atlas texture, never native geometry.
type legacyAtlas struct{ tex *C.SDL_Texture }

func (a *AtlasRenderer) initLegacyAtlas() error {
	a.tex = C.SDL_CreateTexture(a.w.r, pixelFormat, 1, atlasSize, atlasSize)
	if a.tex == nil {
		return sdlError("create atlas")
	}
	if C.voa_SetTextureBlendMode(a.tex, 1) != 0 {
		C.SDL_DestroyTexture(a.tex)
		return sdlError("atlas blending")
	}
	return nil
}
func (a *AtlasRenderer) closeLegacyAtlas() {
	if a.tex != nil {
		C.SDL_DestroyTexture(a.tex)
		a.tex = nil
	}
}
func (a *AtlasRenderer) uploadLegacyAtlas(e atlasEntry, pixels unsafe.Pointer) error {
	rect := C.NativeRect{x: C.int(e.x), y: C.int(e.y), w: C.int(e.w), h: C.int(e.h)}
	if C.voa_UpdateTexture(a.tex, unsafe.Pointer(&rect), pixels, C.int(e.w*4)) != 0 {
		return sdlError("atlas upload")
	}
	return nil
}
func (a *AtlasRenderer) beginLegacyGeometry() error {
	if C.voa_SetRenderDrawBlendMode(a.w.r, 1) != 0 || C.voa_RenderClear(a.w.r) != 0 {
		return sdlError("clear")
	}
	return nil
}
func (a *AtlasRenderer) drawLegacyGeometry(textured bool, vertices []rendergeo.Vertex, indices []rendergeo.Index) error {
	var texture *C.SDL_Texture
	if textured {
		texture = a.tex
	}
	if C.voa_RenderGeometry(a.w.r, texture, nativeVertices(vertices), C.int(len(vertices)), nativeIndices(indices), C.int(len(indices))) != 0 {
		return sdlError("geometry")
	}
	return nil
}
func (a *AtlasRenderer) presentLegacy(shot string, st *AtlasStats) error {
	if shot != "" {
		surf := C.cairo_image_surface_create(0, C.int(a.w.Width), C.int(a.w.Height))
		defer C.cairo_surface_destroy(surf)
		C.cairo_surface_flush(surf)
		if C.voa_read_frame(a.w.r, C.int(a.w.Width), C.int(a.w.Height), pixelFormat, unsafe.Pointer(C.cairo_image_surface_get_data(surf)), C.cairo_image_surface_get_stride(surf)) != 0 {
			return sdlError("read geometry")
		}
		C.cairo_surface_mark_dirty(surf)
		p := C.CString(shot)
		defer C.free(unsafe.Pointer(p))
		if C.cairo_surface_write_to_png(surf, p) != 0 {
			return fmt.Errorf("capture failed")
		}
	}
	presentStart := time.Now()
	if C.voa_present(a.w.r) != 0 {
		return sdlError("present")
	}
	st.Present = time.Since(presentStart)
	return nil
}
func (o *ownCPU) finishLegacy(w *Window, st *AtlasStats, dirty []image.Rectangle, start time.Time) error {
	if C.voa_SetTextureBlendMode(w.t, 0) != 0 {
		return sdlError("own CPU texture mode")
	}
	s := o.Canvas().Surface
	for _, r := range dirty {
		if r.Empty() {
			continue
		}
		rect := C.NativeRect{x: C.int(r.Min.X), y: C.int(r.Min.Y), w: C.int(r.Dx()), h: C.int(r.Dy())}
		if C.voa_UpdateTexture(w.t, unsafe.Pointer(&rect), unsafe.Pointer(&s.Pixels[r.Min.Y*s.W+r.Min.X]), C.int(4*s.W)) != 0 {
			return sdlError("own CPU framebuffer upload")
		}
		st.DirtyPixels += r.Dx() * r.Dy()
		st.PresentationBytes += 4 * r.Dx() * r.Dy()
	}
	st.TextureUpload = time.Since(start)
	start = time.Now()
	// SDL only copies the retained, fully composited opaque pixel buffer.
	if C.voa_RenderCopy(w.r, w.t, nil, nil) != 0 {
		return sdlError("own CPU framebuffer copy")
	}
	st.SDLDraw = time.Since(start)
	return nil
}

func (w *Window) ownPresentLegacy(s *ownraster.Surface) error {
	if C.voa_UpdateTexture(w.t, nil, unsafe.Pointer(&s.Pixels[0]), C.int(4*s.W)) != 0 {
		return sdlError("own framebuffer upload")
	}
	if C.voa_RenderCopy(w.r, w.t, nil, nil) != 0 {
		return sdlError("own framebuffer copy")
	}
	if C.voa_present(w.r) != 0 {
		return sdlError("own framebuffer present")
	}
	return nil
}
