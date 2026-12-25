//go:build linux || (windows && amd64)

package platform

/*
#include "native.h"
*/
import "C"

import (
	"fmt"
	"github.com/Maxiviper117/voa/style"
	"math"
)

// DisplayMetrics separates native event units, real framebuffer pixels and
// semantic UI units (logical DIPs). Scale is pixels per DIP; DPI and pixel
// density are not interchangeable, especially on Windows SDL3.
type DisplayMetrics struct {
	NativeWidth, NativeHeight int
	PixelWidth, PixelHeight   int
	Scale                     float64
}

// NewDisplayMetrics uses the OS content scale when available. For SDL2's
// coordinate-scaled window, use the observed pixel density instead of guessing
// based on a monitor's physical reported DPI. Round only that inferred scale
// to 1/64 to avoid atlas churn from a one-pixel resize rounding difference.
func NewDisplayMetrics(nativeW, nativeH, pixelW, pixelH int, scale float64) DisplayMetrics {
	nativeW, nativeH = max(1, nativeW), max(1, nativeH)
	pixelW, pixelH = max(1, pixelW), max(1, pixelH)
	if !validDisplayScale(scale) {
		scale = math.Round((float64(pixelW)/float64(nativeW)+float64(pixelH)/float64(nativeH))*32) / 64
		if !validDisplayScale(scale) {
			scale = 1
		}
	}
	return DisplayMetrics{nativeW, nativeH, pixelW, pixelH, scale}
}
func validDisplayScale(v float64) bool { return v >= .5 && v <= 8 }

// LogicalSize returns the logical viewport, rounding to the closest DIP for
// compatibility with integer scene dimensions.
func (m DisplayMetrics) LogicalSize() (int, int) {
	return int(math.Round(float64(m.PixelWidth) / m.Scale)), int(math.Round(float64(m.PixelHeight) / m.Scale))
}

// NativeSizeForLogical converts a logical size request to SDL window units.
func (m DisplayMetrics) NativeSizeForLogical(w, h int) (int, int) {
	x, y := m.LogicalToNative(float64(w), float64(h))
	return max(1, int(math.Round(x))), max(1, int(math.Round(y)))
}

// NativeToLogical converts SDL pointer coordinates into UI coordinates.
func (m DisplayMetrics) NativeToLogical(x, y float64) (float64, float64) {
	return x * float64(m.PixelWidth) / float64(m.NativeWidth) / m.Scale, y * float64(m.PixelHeight) / float64(m.NativeHeight) / m.Scale
}

// LogicalToNative maps a logical position back to SDL event units.
func (m DisplayMetrics) LogicalToNative(x, y float64) (float64, float64) {
	return x * m.Scale * float64(m.NativeWidth) / float64(m.PixelWidth), y * m.Scale * float64(m.NativeHeight) / float64(m.PixelHeight)
}

// LogicalRect converts a physical render rectangle to the logical coordinate space.
func (m DisplayMetrics) LogicalRect(r Rect) Rect { return scaleRect(r, 1/m.Scale) }

func scaleRect(r Rect, s float64) Rect { return Rect{X: r.X * s, Y: r.Y * s, W: r.W * s, H: r.H * s} }

// Metrics returns the committed drawable metrics; only the render thread
// mutates them. Input and layout use these same metrics until a new frame.
func (w *Window) Metrics() DisplayMetrics {
	if w == nil {
		return NewDisplayMetrics(1, 1, 1, 1, 1)
	}
	if validDisplayScale(w.metrics.Scale) {
		return w.metrics
	}
	return NewDisplayMetrics(w.Width, w.Height, w.Width, w.Height, 1)
}

// UseLogicalInput selects DIP coordinates for higher-level scene adapters.
// Low-level direct drawing fixtures retain the former physical-coordinate API.
func (w *Window) UseLogicalInput() { w.logicalInput = true }
func (w *Window) inputMetrics() DisplayMetrics {
	m := w.Metrics()
	if !w.logicalInput {
		m.Scale = 1
	}
	return m
}

func (w *Window) queryMetrics() (DisplayMetrics, bool) {
	if w.host != nil {
		m, ok := w.host.metrics()
		if ok && w.fixtureScale != 0 {
			m.Scale = w.fixtureScale
		}
		return m, ok
	}
	var nw, nh, pw, ph C.int
	C.SDL_GetWindowSize(w.w, &nw, &nh)
	if w.cpuPresent != nil {
		width, height, ok := w.cpuPresent.target.size()
		if !ok {
			return DisplayMetrics{}, false
		}
		pw, ph = C.int(width), C.int(height)
	} else if C.voa_GetRendererOutputSize(w.r, &pw, &ph) != 0 {
		return DisplayMetrics{}, false
	}
	if nw <= 0 || nh <= 0 || pw <= 0 || ph <= 0 {
		return DisplayMetrics{}, false
	}
	scale := float64(C.voa_display_scale(w.w))
	if w.fixtureScale != 0 {
		scale = w.fixtureScale
	}
	return NewDisplayMetrics(int(nw), int(nh), int(pw), int(ph), scale), true
}
func (w *Window) setMetrics(m DisplayMetrics) {
	w.metrics = m
	w.Width, w.Height = m.PixelWidth, m.PixelHeight
	w.metricsDirty = false
}

// PollDisplayMetrics catches a monitor/content-scale transition even if a
// legacy SDL platform does not produce a dedicated display-change event.
func (w *Window) PollDisplayMetrics() {
	if m, ok := w.queryMetrics(); ok && m != w.Metrics() {
		w.metricsDirty = true
	}
}

// SetDisplayScaleFixture simulates a content-scale transition using the real
// software drawable, not SDL's physical-monitor reporting. The logical size
// is preserved while SDL is asked to resize to the appropriate native size.
func (w *Window) SetDisplayScaleFixture(scale float64) error {
	if w.state == nil || !validDisplayScale(scale) {
		return fmt.Errorf("invalid fixture scale or window")
	}
	m := w.Metrics()
	lw, lh := m.LogicalSize()
	w.fixtureScale = scale
	m.Scale = scale
	nw, nh := m.NativeSizeForLogical(lw, lh)
	if w.host != nil {
		if !w.host.resize(nw, nh) {
			return fmt.Errorf("native host resize failed")
		}
		if err := w.host.pump(); err != nil {
			return err
		}
	} else {
		C.SDL_SetWindowSize(w.w, C.int(nw), C.int(nh))
		C.SDL_PumpEvents()
	}
	w.metricsDirty = true
	return nil
}

func scaleStyle(s style.Style, f float64) style.Style {
	s.W *= f
	s.H *= f
	s.Gap *= f
	s.PX *= f
	s.PY *= f
	s.Radius *= f
	s.Size *= f
	s.BorderWidth *= f
	s.RingWidth *= f
	return s
}

type styleRestore struct {
	n      *Node
	st     style.Style
	abs    *Rect
	scroll float64
}

// Scale the render-local style/absolute geometry while laying out and
// preparing physical glyphs and vertices. Restore authored styles even when
// preparation fails. The node's physical Bounds remain the retained geometry.
func withScaledStyles(root *Node, scale float64) func() {
	if scale == 1 {
		return func() {}
	}
	var restore []styleRestore
	var visit func(*Node)
	visit = func(n *Node) {
		restore = append(restore, styleRestore{n, n.Style, n.Absolute, n.ScrollY})
		n.Style = scaleStyle(n.Style, scale)
		n.ScrollY *= scale
		n.MeasuredWidth *= scale
		n.MeasuredHeight *= scale
		if n.Absolute != nil {
			b := scaleRect(*n.Absolute, scale)
			n.Absolute = &b
		}
		for _, c := range n.Children {
			visit(c)
		}
	}
	visit(root)
	return func() {
		for _, r := range restore {
			r.n.Style = r.st
			r.n.Absolute = r.abs
			r.n.ScrollY = r.scroll
			r.n.MeasuredWidth /= scale
			r.n.MeasuredHeight /= scale
		}
	}
}
func (a *AtlasRenderer) withScaledStyles(root *Node) func() {
	return withScaledStyles(root, a.w.Metrics().Scale)
}
