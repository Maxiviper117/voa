//go:build linux || (windows && amd64)

package platform

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/platform/display"
	"github.com/Maxiviper117/voa/style"
)

// DisplayMetrics is the production portable native/physical/DIP contract.
type DisplayMetrics = display.Metrics

// NewDisplayMetrics creates metrics using the OS content scale or observed
// drawable/native density if that scale is unavailable.
func NewDisplayMetrics(nativeW, nativeH, pixelW, pixelH int, scale float64) DisplayMetrics {
	return display.NewMetrics(nativeW, nativeH, pixelW, pixelH, scale)
}
func validDisplayScale(v float64) bool { return display.ValidScale(v) }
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
	return w.queryLegacyMetrics()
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
		w.resizeLegacyWindow(nw, nh)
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
