package gpuraster

import (
	"fmt"
	"strings"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

// Frame holds either a device-resident image or an opaque CPU surface.
// The output is borrowed until the next Render or Close, and the native
// texture is only usable from the compute context's share group.
type Frame struct {
	Texture        uint32
	CPU            *ownraster.Surface
	Transfer       Stats
	FallbackReason string
}

// Canvas wraps the experimental compute path with an independent ownraster
// fallback. All calls are synchronous and owned by one goroutine; this probe
// deliberately does not hand a texture name to SDL's unrelated device.
type Canvas struct {
	gpu                    *GPU
	cpu                    *ownraster.DynamicComposer
	surface                *ownraster.Surface
	width, height, workers int
	fallbackReason         string
	mode                   ownraster.SIMDMode
	closed                 bool
}

func softwareRenderer(name string) bool {
	s := strings.ToLower(name)
	for _, word := range []string{"llvmpipe", "softpipe", "swrast", "software", "swiftshader", "lavapipe", "basic render driver", "gdi generic"} {
		if strings.Contains(s, word) {
			return true
		}
	}
	return false
}

// OpenAuto uses a supported non-software compute context when possible and
// otherwise retains the CPU implementation. Open remains available for
// explicit software-driver conformance tests. Driver name checks recognize
// common software backends; non-matching names are not proof of hardware speed.
func OpenAuto(w, h, maxEdges, workers int) (*Canvas, error) {
	if w <= 0 || h <= 0 || w > 16384 || h > 16384 || workers <= 0 || maxEdges <= 0 || maxEdges > 65536 {
		return nil, fmt.Errorf("invalid automatic raster configuration")
	}
	g, err := Open(w, h, maxEdges)
	reason := ""
	if err != nil {
		reason = err.Error()
	}
	if g != nil && softwareRenderer(g.Renderer) {
		reason = "software GL driver: " + g.Renderer
		if e := g.Close(); e != nil {
			return nil, e
		}
		g = nil
	}
	return newCanvas(w, h, workers, g, reason), nil
}

func newCanvas(w, h, workers int, g *GPU, reason string) *Canvas {
	modes := ownraster.AvailableSIMD()
	return &Canvas{gpu: g, width: w, height: h, workers: workers, fallbackReason: reason, mode: modes[len(modes)-1]}
}

// Render leaves a supported compute frame on the device. A failed GPU
// dispatch (including bounded edge/crossing overflow) never publishes
// partially rendered pixels: the original commands are recomposed on CPU.
func (c *Canvas) Render(ops []ownraster.CurveDraw, bg uint32) (Frame, error) {
	if c == nil || c.closed {
		return Frame{}, fmt.Errorf("raster canvas closed")
	}
	reason := c.fallbackReason
	if c.gpu != nil {
		if !c.gpu.owner() {
			return Frame{}, fmt.Errorf("raster canvas requires owning GPU OS thread")
		}
		st, e := c.gpu.Render(ops, bg)
		if e == nil {
			return Frame{Texture: c.gpu.Texture(), Transfer: st}, nil
		}
		reason = e.Error()
	}
	if c.cpu == nil {
		r, e := ownraster.NewDynamicComposer(c.width, c.height, 32, c.workers, ownraster.DynamicStaged, ownraster.CoverageSIMDBuckets)
		if e != nil {
			return Frame{}, e
		}
		c.cpu = r
		c.surface = ownraster.New(c.width, c.height)
	}
	if e := c.cpu.RenderCurves(c.surface, ops, bg, c.mode); e != nil {
		return Frame{}, e
	}
	return Frame{CPU: c.surface, FallbackReason: reason}, nil
}

// Close releases the GPU context first, then the CPU worker pool.
func (c *Canvas) Close() error {
	if c == nil || c.closed {
		return nil
	}
	if c.gpu != nil {
		if e := c.gpu.Close(); e != nil {
			return e
		}
		c.gpu = nil
	}
	if c.cpu != nil {
		c.cpu.Close()
		c.cpu = nil
	}
	c.surface = nil
	c.closed = true
	return nil
}
