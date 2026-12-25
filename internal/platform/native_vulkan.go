//go:build linux || (windows && amd64)

package platform

/*
#include "native.h"
*/
import "C"

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"runtime"
	"time"

	"github.com/Maxiviper117/voa/internal/platform/vulkan"
)

type vulkanGeometry struct {
	atlas    vulkan.Atlas
	vertices []vulkan.Vertex
	batches  []vulkan.Batch
	capture  bool
}

func (g *vulkanGeometry) begin() {
	g.vertices = g.vertices[:0]
	g.batches = g.batches[:0]
}

func (g *vulkanGeometry) draw(textured bool, vertices []C.GPUVertex, indices []C.int, width, height int) error {
	if len(indices)%3 != 0 {
		return fmt.Errorf("invalid triangle range")
	}
	first := len(g.vertices)
	for _, i := range indices {
		if i < 0 || int(i) >= len(vertices) {
			return fmt.Errorf("invalid vertex index")
		}
		v := vertices[i]
		p := vulkan.Vertex{X: float32(v.position.x), Y: float32(v.position.y), R: float32(v.color.r) / float32(C.channelMax), G: float32(v.color.g) / float32(C.channelMax), B: float32(v.color.b) / float32(C.channelMax), A: float32(v.color.a) / float32(C.channelMax), U: float32(v.tex_coord.x), V: float32(v.tex_coord.y)}
		if textured {
			p.Mask = 1
		}
		g.vertices = append(g.vertices, p)
	}
	g.batches = append(g.batches, vulkan.Batch{First: uint32(first), Count: uint32(len(indices)), Width: uint32(width), Height: uint32(height)})
	return nil
}

func linearColor(v float32) float32 {
	// The background is a constant dark sRGB color. Its linear value is
	// computed once below rather than applying gamma twice on the GPU.
	if v <= 0.04045 {
		return v / 12.92
	}
	return float32(math.Pow(float64((v+0.055)/1.055), 2.4))
}

func (g *vulkanGeometry) finish(w *Window, st *AtlasStats) error {
	before := w.vulkan.Stats().AtlasUploads
	ok, err := w.vulkan.Draw(uint32(w.Width), uint32(w.Height), [3]float32{linearColor(2. / 255), linearColor(6. / 255), linearColor(23. / 255)}, g.vertices, g.batches, g.atlas, g.capture)
	if err != nil {
		return renderError{err}
	}
	st.UploadBytes += int(w.vulkan.Stats().AtlasUploads-before) * vulkan.AtlasSize * vulkan.AtlasSize
	st.Deferred = !ok
	return nil
}

func openVulkanRenderer(title string, width, height int, policy Renderer) (*Window, *AtlasRenderer, error) {
	runtime.LockOSThread()
	h := openNativeHost(title, width, height)
	if h == nil {
		runtime.UnlockOSThread()
		return nil, nil, fmt.Errorf("native Vulkan window unavailable")
	}
	s, ok := h.gpuSurface()
	if !ok {
		h.close()
		runtime.UnlockOSThread()
		return nil, nil, fmt.Errorf("native Vulkan handles unavailable")
	}
	return pairVulkanHost(h, s, policy)
}

// OpenVulkanFixture creates a genuinely headless Vulkan renderer without an SDL
// window, with software drivers admitted only for explicit verification.
func OpenVulkanFixture(width, height int) (*Window, *AtlasRenderer, error) {
	runtime.LockOSThread()
	h := newNativeHostFixture(width, height)
	if h == nil {
		runtime.UnlockOSThread()
		return nil, nil, fmt.Errorf("native Vulkan fixture unavailable")
	}
	return pairVulkanHost(h, vulkan.Surface{Headless: true, Validation: true, Readback: true}, GPU)
}

func pairVulkanHost(h windowHost, s vulkan.Surface, policy Renderer) (*Window, *AtlasRenderer, error) {
	w := &Window{host: h, state: &presentation{policy: policy}, accelerated: true}
	var err error
	w.vulkan, err = vulkan.Open(s)
	if err != nil {
		w.Close()
		return nil, nil, err
	}
	m, ok := w.queryMetrics()
	if !ok {
		w.Close()
		return nil, nil, fmt.Errorf("native Vulkan metrics unavailable")
	}
	w.setMetrics(m)
	w.surface = C.cairo_image_surface_create(0, 1, 1)
	w.c = C.cairo_create(w.surface)
	a, err := NewAtlasRenderer(w)
	if err != nil {
		w.Close()
		return nil, nil, err
	}
	return w, a, nil
}

func (a *AtlasRenderer) rebuildVulkan(lost bool, m DisplayMetrics) error {
	w := a.w
	if lost && w.state.policy == GPU {
		return fmt.Errorf("Vulkan device lost; explicit GPU prevents software fallback")
	}
	old := w.Metrics()
	w.setMetrics(m)
	if lost {
		w.vulkan.Close()
		w.vulkan = nil
		w.accelerated = false
		h, ok := w.host.(*nativeWindowHost)
		if !ok {
			return fmt.Errorf("native Vulkan host unavailable for CPU fallback")
		}
		target := h.cpuSurface()
		if target == nil {
			return fmt.Errorf("native CPU fallback unavailable")
		}
		w.cpuPresent = &cpuPresentation{target: target}
	}
	if lost || old.Scale != m.Scale {
		a.Close()
		next, err := NewAtlasRenderer(w)
		if err != nil {
			return err
		}
		*a = *next
		if lost {
			if err := a.UseOwnCPU(); err != nil {
				return err
			}
		}
	}
	a.ready = false
	if w.state.root != nil {
		_, err := a.prepareMotionScene(w.state.root)
		return err
	}
	return nil
}

// VulkanFixtureStats returns native GPU counters for acceptance tests.
func (w *Window) VulkanFixtureStats() vulkan.Stats {
	if w.vulkan == nil {
		return vulkan.Stats{}
	}
	return w.vulkan.Stats()
}

// VulkanFixturePixels copies the latest GPU target for explicit headless tests.
func (w *Window) VulkanFixturePixels() (*image.RGBA, error) {
	if w.vulkan == nil {
		return nil, fmt.Errorf("native Vulkan backend unavailable")
	}
	s := w.vulkan.Stats()
	if s.Width == 0 || s.Height == 0 {
		return nil, fmt.Errorf("no Vulkan frame")
	}
	out := image.NewRGBA(image.Rect(0, 0, int(s.Width), int(s.Height)))
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		ok, err := w.vulkan.Read(out.Pix)
		if err != nil {
			return nil, err
		}
		if ok {
			if s.Format == 44 || s.Format == 50 {
				for i := 0; i < len(out.Pix); i += 4 {
					out.Pix[i], out.Pix[i+2] = out.Pix[i+2], out.Pix[i]
				}
			}
			return out, nil
		}
		time.Sleep(time.Millisecond)
	}
	return nil, fmt.Errorf("Vulkan readback timeout")
}

func (w *Window) captureVulkan(path string) error {
	img, err := w.VulkanFixturePixels()
	if err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
