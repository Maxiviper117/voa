package rendergeo

import (
	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
	"image"
	"math"
)

// ScaleStyle converts authored logical style dimensions to physical pixels.
func ScaleStyle(s style.Style, f float64) style.Style {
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

// ScaleRect scales logical coordinates in both axes.
func ScaleRect(r scene.Rect, f float64) scene.Rect {
	return scene.Rect{X: r.X * f, Y: r.Y * f, W: r.W * f, H: r.H * f}
}

type styleRestore struct {
	n      *scene.Node
	st     style.Style
	abs    *scene.Rect
	scroll float64
}

// WithScaledStyles scales the render-owned tree during measurement/layout,
// then restores authored styles and measured logical sizes. Bounds remain
// physical; native hit testing converts those same presented bounds to DIPs.
func WithScaledStyles(root *scene.Node, scale float64) func() {
	if scale == 1 {
		return func() {}
	}
	var restore []styleRestore
	var visit func(*scene.Node)
	visit = func(n *scene.Node) {
		restore = append(restore, styleRestore{n, n.Style, n.Absolute, n.ScrollY})
		n.Style = ScaleStyle(n.Style, scale)
		n.ScrollY *= scale
		n.MeasuredWidth *= scale
		n.MeasuredHeight *= scale
		if n.Absolute != nil {
			b := ScaleRect(*n.Absolute, scale)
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

// MeasureTree applies native text metrics to the same scene layout model
// used by the production desktop renderer. The provider receives physical style.
func MeasureTree(root *scene.Node, scale float64, measure func(style.Style, string) (float64, float64, error)) error {
	if label := root.DisplayLabel(); root.Kind != "box" && root.Kind != "icon" && label != "" {
		w, h, e := measure(root.Style, label)
		if e != nil {
			return e
		}
		root.MeasuredWidth = math.Ceil(w) + 3*scale
		root.MeasuredHeight = math.Ceil(h)
	}
	for _, c := range root.Children {
		if e := MeasureTree(c, scale, measure); e != nil {
			return e
		}
	}
	return nil
}

// PaintClip computes the node's visible content intersection.
func PaintClip(n *scene.Node) scene.Rect {
	if n.Clip != nil {
		return scene.Intersect(n.Bounds, *n.Clip)
	}
	return n.Bounds
}

// TextPixelClip uses exact pixel-center ownership to preserve already
// phase-rasterized glyph sampling at fractional clip edges.
func TextPixelClip(b scene.Rect) image.Rectangle {
	return image.Rect(int(math.Ceil(b.X-.5)), int(math.Ceil(b.Y-.5)), int(math.Ceil(b.X+b.W-.5)), int(math.Ceil(b.Y+b.H-.5)))
}

// LabelOrigin returns the exact desktop text anchor in physical coordinates.
func LabelOrigin(n *scene.Node, width, baselineOffset float64) (float64, float64) {
	b, s := n.Bounds, n.Style
	x := b.X + s.PX
	if n.IsButton() {
		x = b.X + (b.W-width)/2
	}
	return x, b.Y + b.H/2 + baselineOffset
}

// MaskQuad contains a cropped destination and its original mask origin.
type MaskQuad struct {
	X, Y, Left, Top, Right, Bottom float64
	Src                            ownraster.Rect
}

// CropMask rounds placement to the device grid, then clips without resampling.
func CropMask(w, h int, x, y float64, clip scene.Rect) (MaskQuad, bool) {
	if w <= 0 || h <= 0 {
		return MaskQuad{}, false
	}
	x, y = math.Round(x), math.Round(y)
	l, t := max(x, clip.X), max(y, clip.Y)
	r, b := min(x+float64(w), clip.X+clip.W), min(y+float64(h), clip.Y+clip.H)
	if r <= l || b <= t {
		return MaskQuad{}, false
	}
	return MaskQuad{X: x, Y: y, Left: l, Top: t, Right: r, Bottom: b, Src: ownraster.Rect{X: l - x, Y: t - y, W: r - l, H: b - t}}, true
}

// AppendQuad writes the canonical four vertices and six indices used by
// CPU, native Vulkan and optional legacy backends.
func AppendQuad(vertices []Vertex, indices []Index, l, t, r, b, u1, v1, u2, v2 float64, rgb uint32, alpha uint8) ([]Vertex, []Index) {
	base := Index(len(vertices))
	a, z, c, d := New(l, t, u1, v1, rgb), New(r, t, u2, v1, rgb), New(r, b, u2, v2, rgb), New(l, b, u1, v2, rgb)
	a.Color.A, z.Color.A, c.Color.A, d.Color.A = FromByte(alpha), FromByte(alpha), FromByte(alpha), FromByte(alpha)
	return append(vertices, a, z, c, d), append(indices, base, base+1, base+2, base, base+2, base+3)
}

// CandidateRect is the physical native IME candidate anchor. It uses the
// same scaled padding, caret position and narrow-field clamp as editor paint.
func CandidateRect(b scene.Rect, s style.Style, scale, caret float64) scene.Rect {
	x := min(b.X+b.W-3*scale, max(b.X, b.X+s.PX+caret)+scale)
	return scene.Rect{X: x, Y: b.Y + 9*scale, W: 1.5 * scale, H: max(0, b.H-18*scale)}
}
