//go:build pixman && linux && !sdl3gpu

package platform

/*
#cgo pkg-config: pixman-1
#include "voa_pixman.h"
*/
import "C"
import (
	"fmt"
	"unsafe"
)

type pixmanBackend struct{ p *C.VoaPixman }

func (p *pixmanBackend) open(w, h int) error {
	p.p = C.vp_open(C.int(w), C.int(h))
	if p.p == nil {
		return fmt.Errorf("Pixman framebuffer allocation failed")
	}
	return nil
}
func (p *pixmanBackend) close() {
	if p.p != nil {
		C.vp_close(p.p)
		p.p = nil
	}
}
func (p *pixmanBackend) upload(x, y, w, h int, data unsafe.Pointer) {
	C.vp_upload(p.p, C.int(x), C.int(y), C.int(w), C.int(h), (*C.uint32_t)(data))
}
func (*pixmanBackend) enabled() bool { return true }
func (a *AtlasRenderer) drawPixman(poses []LayerPose, spans, texts []vertexSpan, st *AtlasStats, start motionClock) error {
	a.motionSolid = append(a.motionSolid[:0], a.solid...)
	a.motionText = append(a.motionText[:0], a.textured...)
	for i, p := range poses {
		applyPose(a.motionSolid, spans[i], p)
		applyPose(a.motionText, texts[i], p)
	}
	st.Prepare = start.elapsed()
	rasterStart := motionClock(C.SDL_GetPerformanceCounter())
	C.vp_clear(a.pix.p)
	draw := func(text bool, v []C.GPUVertex, indices []C.int) error {
		if len(indices) == 0 {
			return nil
		}
		var rc C.int
		if text {
			rc = C.vp_text(a.pix.p, &v[0], &indices[0], C.int(len(indices)))
		} else {
			rc = C.vp_solids(a.pix.p, &v[0], &indices[0], C.int(len(indices)))
		}
		st.GeometryCalls++
		if rc == -2 {
			return fmt.Errorf("Pixman prototype does not support rotated text")
		}
		if rc != 0 {
			return fmt.Errorf("Pixman raster failed")
		}
		return nil
	}
	if err := draw(false, a.motionSolid, staticIndices(a.solidIndices, spans)); err != nil {
		return err
	}
	if err := draw(true, a.motionText, staticIndices(a.texturedIndices, texts)); err != nil {
		return err
	}
	for i, r := range spans {
		if err := draw(false, a.motionSolid, a.solidIndices[r.indexStart:r.indexEnd]); err != nil {
			return err
		}
		tr := texts[i]
		if err := draw(true, a.motionText, a.texturedIndices[tr.indexStart:tr.indexEnd]); err != nil {
			return err
		}
	}
	st.Raster = rasterStart.elapsed()
	st.FrameUploadBytes = a.w.Width * a.w.Height * 4
	if C.voa_UpdateTexture(a.w.t, nil, unsafe.Pointer(a.pix.p.pixels), C.int(a.w.Width*4)) != 0 {
		return sdlError("Pixman upload")
	}
	if C.voa_RenderClear(a.w.r) != 0 || C.voa_RenderCopy(a.w.r, a.w.t, nil, nil) != 0 {
		return sdlError("Pixman present copy")
	}
	return nil
}
