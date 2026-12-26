//go:build !android && (linux || (windows && amd64))

package platform

/*
#include "native.h"
*/
import "C"

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"image"
	"image/png"
	"math"
	"os"
	"runtime"
	"slices"
	"sync/atomic"
	"time"

	"github.com/Maxiviper117/voa/internal/platform/vulkan"
)

var vkGeometryRevision atomic.Uint64

type vulkanGeometry struct {
	atlas     vulkan.Atlas
	vertices  []vulkan.Vertex
	batches   []vulkan.DrawBatch
	dynamic   []vulkan.Vertex
	stable    []vulkan.Batch
	layers    []*Node
	revision  uint64
	capture   bool
	reference bool
}

func (g *vulkanGeometry) invalidate() { g.revision = 0 }

func (g *vulkanGeometry) begin() {
	g.invalidate()
	g.vertices = g.vertices[:0]
	g.dynamic = g.dynamic[:0]
	g.batches = g.batches[:0]
}

func appendVulkanVertices(target *[]vulkan.Vertex, textured bool, vertices []rendergeo.Vertex, indices []rendergeo.Index, width, height int) (vulkan.Batch, error) {
	if len(indices)%3 != 0 {
		return vulkan.Batch{}, fmt.Errorf("invalid triangle range")
	}
	first := len(*target)
	for _, i := range indices {
		if i < 0 || int(i) >= len(vertices) {
			return vulkan.Batch{}, fmt.Errorf("invalid vertex index")
		}
		v := vertices[i]
		p := vulkan.Vertex{X: float32(v.Position.X), Y: float32(v.Position.Y), R: float32(v.Color.R) / float32(rendergeo.ChannelMax), G: float32(v.Color.G) / float32(rendergeo.ChannelMax), B: float32(v.Color.B) / float32(rendergeo.ChannelMax), A: float32(v.Color.A) / float32(rendergeo.ChannelMax), U: float32(v.TexCoord.X), V: float32(v.TexCoord.Y)}
		if textured {
			p.Mask = 1
		}
		*target = append(*target, p)
	}
	return vulkan.Batch{First: uint32(first), Count: uint32(len(indices)), Width: uint32(width), Height: uint32(height)}, nil
}

func (g *vulkanGeometry) draw(textured bool, vertices []rendergeo.Vertex, indices []rendergeo.Index, width, height int) error {
	batch, err := appendVulkanVertices(&g.vertices, textured, vertices, indices, width, height)
	if err == nil {
		g.batches = append(g.batches, vulkan.DrawBatch{Batch: batch, Pose: vulkan.IdentityPose()})
	}
	return err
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
	if host, ok := w.host.(interface{ prepareGPU(int, int) (bool, error) }); ok {
		ready, err := host.prepareGPU(w.Width, w.Height)
		if err != nil {
			return renderError{err}
		}
		if !ready {
			st.Deferred = true
			return nil
		}
	}
	before := w.vulkan.Stats()
	atlas := g.atlas
	if g.reference {
		atlas.Base = 0
		atlas.Changes = nil
	}
	ok, err := w.vulkan.DrawScene(uint32(w.Width), uint32(w.Height), [3]float32{linearColor(2. / 255), linearColor(6. / 255), linearColor(23. / 255)}, g.vertices, g.revision, g.dynamic, g.batches, atlas, g.capture)
	if err != nil {
		return renderError{err}
	}
	after := w.vulkan.Stats()
	st.UploadBytes += int(after.AtlasBytes - before.AtlasBytes)
	st.GeometryUploadBytes += int(after.GeometryBytes - before.GeometryBytes)
	st.DynamicGeometryBytes += int(after.DynamicBytes - before.DynamicBytes)
	st.StagingBytes += int(after.StagingBytes - before.StagingBytes)
	st.Deferred = !ok
	return nil
}

// drawVulkanMotion caches static and per-layer original vertices. Only poses
// and coverage requiring subpixel rerasterization change on a warm frame.
func (a *AtlasRenderer) drawVulkanMotion(poses []LayerPose, spans, textSpans []vertexSpan, st *AtlasStats, start motionClock, shot string) error {
	g := &a.vkGeometry
	g.capture = shot != ""
	width, height := a.w.Width, a.w.Height
	if g.revision == 0 || !slices.EqualFunc(g.layers, poses, func(n *Node, p LayerPose) bool { return n == p.Node }) {
		g.begin()
		g.stable = g.stable[:0]
		g.layers = g.layers[:0]
		appendStable := func(textured bool, v []rendergeo.Vertex, indices []rendergeo.Index) error {
			b, e := appendVulkanVertices(&g.vertices, textured, v, indices, width, height)
			if e == nil {
				g.stable = append(g.stable, b)
			}
			return e
		}
		if e := appendStable(false, a.solid, staticIndices(a.solidIndices, spans)); e != nil {
			return e
		}
		if e := appendStable(true, a.textured, staticIndices(a.texturedIndices, textSpans)); e != nil {
			return e
		}
		for i, p := range poses {
			r, t := spans[i], textSpans[i]
			if e := appendStable(false, a.solid, a.solidIndices[r.IndexStart:r.IndexEnd]); e != nil {
				return e
			}
			if e := appendStable(true, a.textured, a.texturedIndices[t.IndexStart:t.IndexEnd]); e != nil {
				return e
			}
			g.layers = append(g.layers, p.Node)
		}
		g.revision = vkGeometryRevision.Add(1)
	}
	g.dynamic = g.dynamic[:0]
	g.batches = g.batches[:0]
	add := func(b vulkan.Batch, p vulkan.Pose, dynamic uint32) {
		if b.Count == 0 {
			return
		}
		g.batches = append(g.batches, vulkan.DrawBatch{Batch: b, Pose: p, Dynamic: dynamic})
	}
	add(g.stable[0], vulkan.IdentityPose(), 0)
	add(g.stable[1], vulkan.IdentityPose(), 0)
	for i, p := range poses {
		sn, cs := math.Sincos(p.Angle)
		pose := vulkan.Pose{CX: float32(p.Node.Bounds.X + p.Node.Bounds.W/2), CY: float32(p.Node.Bounds.Y + p.Node.Bounds.H/2), CS: float32(cs * p.Scale), SN: float32(sn * p.Scale), X: float32(p.X), Y: float32(p.Y), Opacity: float32(p.Opacity)}
		if a.rerasterShapePose(p) {
			v, indices := a.coveragePose(p)
			b, e := appendVulkanVertices(&g.dynamic, false, v, indices, width, height)
			if e != nil {
				return e
			}
			add(b, vulkan.IdentityPose(), 1)
		} else {
			add(g.stable[2+2*i], pose, 0)
		}
		add(g.stable[3+2*i], pose, 0)
	}
	st.GeometryCalls = len(g.batches)
	st.Prepare = start.elapsed()
	return g.finish(a.w, st)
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
		if policy == Auto {
			if cpu := h.cpuSurface(); cpu != nil {
				return pairNativeHost(h, cpu, policy)
			}
		}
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
	if hook, ok := h.(interface{ gpuPresentHook() (uintptr, uintptr) }); ok {
		s.PresentHook, s.PresentContext = hook.gpuPresentHook()
	}
	w.vulkan, err = vulkan.Open(s)
	if err != nil {
		// The failed Vulkan probe has already released its own resources.
		// Preserve the native drawable and owner thread, rather than recreate
		// a window/connection just to qualify the CPU renderer.
		if policy == Auto {
			if provider, ok := h.(interface{ cpuSurface() cpuSurface }); ok {
				if target := provider.cpuSurface(); target != nil {
					win, atlas, fallback := pairNativeHost(h, target, policy)
					if fallback == nil {
						return win, atlas, nil
					}
					return nil, nil, fmt.Errorf("Vulkan startup: %v; CPU fallback: %w", err, fallback)
				}
			}
		}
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
		h, ok := w.host.(interface{ cpuSurface() cpuSurface })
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
