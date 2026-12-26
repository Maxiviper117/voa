//go:build !android && (linux || (windows && amd64))

package platform

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/rendergeo"
)

// UseBlend2D opts an empty atlas into the optional Blend2D software prototype.
// The window must use SDL's software renderer. Workers is the total render
// thread count; one selects synchronous rendering.
func (a *AtlasRenderer) UseBlend2D(workers int) error {
	if a.ready || len(a.entries) != 0 || a.own != nil {
		return fmt.Errorf("select Blend2D before preparing a scene")
	}
	name, _ := a.w.Backend()
	if name != "software" {
		return fmt.Errorf("Blend2D requires an SDL software window")
	}
	if workers < 1 || workers > 16 {
		return fmt.Errorf("Blend2D workers must be between 1 and 16")
	}
	return a.blend.open(a.w, workers)
}

// UseTiledBlend2D selects the experimental retained tile compositor. When
// verify is true, each frame is checked against a full repaint of the same commands.
func (a *AtlasRenderer) UseTiledBlend2D(workers int, verify bool) error {
	if err := a.UseBlend2D(workers); err != nil {
		return err
	}
	a.blend.enableTiles(verify)
	return nil
}

func (a *AtlasRenderer) beginGeometry() error {
	if a.w.vulkan != nil {
		a.vkGeometry.begin()
		return nil
	}
	if a.own != nil {
		a.own.Canvas().Begin()
		return nil
	}
	if a.blend.enabled() {
		return a.blend.begin()
	}
	return a.beginLegacyGeometry()
}
func (a *AtlasRenderer) drawGeometry(textured bool, vertices []rendergeo.Vertex, indices []rendergeo.Index) error {
	if a.w.vulkan != nil {
		return a.vkGeometry.draw(textured, vertices, indices, a.w.Width, a.w.Height)
	}
	if a.own != nil {
		return a.own.Draw(textured, vertices, indices)
	}
	if a.blend.enabled() {
		return a.blend.draw(textured, vertices, indices)
	}
	return a.drawLegacyGeometry(textured, vertices, indices)
}
func (a *AtlasRenderer) finishGeometry(st *AtlasStats) error {
	if a.w.vulkan != nil {
		return a.vkGeometry.finish(a.w, st)
	}
	if a.own != nil {
		return a.own.finish(a.w, st)
	}
	if a.blend.enabled() {
		return a.blend.finish(a.w, st)
	}
	return nil
}
