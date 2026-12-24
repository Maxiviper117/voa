package ownraster

import (
	"fmt"
	"image"
	"math"
	"slices"
)

const (
	layerMaxAxis   = 16384
	layerMaxPixels = 16 << 20
	layerMaxOffset = 1 << 28
)

// LayerShadow describes a drop shadow from the isolated layer's alpha channel.
// Radius is the support radius of a separable box filter, not a Gaussian sigma.
// Offset is in device pixels; Color contains RGB, and Opacity is independent.
type LayerShadow struct {
	Offset  image.Point
	Radius  int
	Color   uint32
	Opacity uint8
}

// LayerPlacement places a cached layer in its parent's device-pixel coordinates.
// At is the floor of its translation; FractionX and FractionY add 1/256-pixel
// offsets. Integer positions use direct copies/blends; noninteger positions
// are bilinearly filtered in premultiplied space with transparent padding.
// Opacity applies once to the isolated group (including its shadow).
// When ClipEnabled is true, Clip is an explicit parent-coordinate viewport.
type LayerPlacement struct {
	Layer                *Layer
	At                   image.Point
	FractionX, FractionY uint8
	Opacity              uint8
	Clip                 image.Rectangle
	ClipEnabled          bool
}

// WithTranslation returns a placement translated to the nearest 1/256 device
// pixel, including negative coordinates. Other placement fields are preserved.
func (p LayerPlacement) WithTranslation(x, y float64) (LayerPlacement, error) {
	if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) ||
		x < -layerMaxOffset || x > layerMaxOffset || y < -layerMaxOffset || y > layerMaxOffset {
		return p, fmt.Errorf("invalid layer translation")
	}
	x, y = math.Round(x*256)/256, math.Round(y*256)/256
	ix, iy := math.Floor(x), math.Floor(y)
	p.At = image.Pt(int(ix), int(iy))
	p.FractionX, p.FractionY = uint8((x-ix)*256), uint8((y-iy)*256)
	return p, nil
}

// LayerOperation is either a painted compact coverage mask or a child layer.
// Exactly one of Mask and Child.Layer must be supplied. For a child operation,
// placement and clip come from Child; for a mask, use At, Opacity and Clip.
type LayerOperation struct {
	Mask        *StripMask
	At          image.Point
	Color       uint32
	Opacity     uint8
	Clip        image.Rectangle
	ClipEnabled bool
	Child       LayerPlacement
}

type retainedOperation struct {
	LayerOperation
	childRevision uint64
}

type layerRun struct {
	start, end int
	opaque     bool
}

// layerBitmap stores premultiplied ARGB8, including transparent pixels. Bounds
// may extend to negative coordinates when the layer projects a shadow.
type layerBitmap struct {
	bounds image.Rectangle
	pix    []uint32
	runs   []layerRun
	rows   []int
}

func (b *layerBitmap) reset(bounds image.Rectangle) {
	b.bounds = bounds
	b.pix = resizeLayers(b.pix, bounds.Dx()*bounds.Dy())
	clear(b.pix)
	b.runs = b.runs[:0]
	b.rows = resizeLayers(b.rows, bounds.Dy()+1)
}

func resizeLayers[T any](s []T, n int) []T {
	if cap(s) < n {
		return make([]T, n)
	}
	return s[:n]
}

// The run plan is generated only on content changes. A moved opaque panel
// becomes clipped row copies; sparse transparent areas are never visited.
func (b *layerBitmap) indexRuns() {
	b.runs = b.runs[:0]
	w := b.bounds.Dx()
	for y := 0; y < b.bounds.Dy(); y++ {
		b.rows[y] = len(b.runs)
		row := b.pix[y*w : (y+1)*w]
		for x := 0; x < w; {
			alpha := row[x] >> 24
			if alpha == 0 {
				x++
				continue
			}
			opaque := alpha == 255
			end := x + 1
			for end < w {
				a := row[end] >> 24
				if a == 0 || (a == 255) != opaque {
					break
				}
				end++
			}
			b.runs = append(b.runs, layerRun{x, end, opaque})
			x = end
		}
	}
	b.rows[len(b.rows)-1] = len(b.runs)
}

// Layer is a retained isolated CPU group. It owns copied coverage masks and
// cached pixels. Setters and composition must be serialized on the render
// thread; share immutable scene snapshots across threads, not this cache.
type Layer struct {
	bounds       image.Rectangle
	ops          []retainedOperation
	shadow       LayerShadow
	dirty        bool
	revision     uint64
	body, effect layerBitmap
	result       *layerBitmap
	blurRows     []uint32
	blurSums     []uint32
}

// NewLayer constructs a local layer with origin (0,0) and explicit dimensions.
func NewLayer(width, height int) (*Layer, error) {
	if width <= 0 || height <= 0 || width > layerMaxAxis || height > layerMaxAxis || int64(width)*int64(height) > layerMaxPixels {
		return nil, fmt.Errorf("invalid layer dimensions %dx%d", width, height)
	}
	return &Layer{bounds: image.Rect(0, 0, width, height), dirty: true}, nil
}

func validLayerPosition(p image.Point) bool {
	return p.X >= -layerMaxOffset && p.X <= layerMaxOffset && p.Y >= -layerMaxOffset && p.Y <= layerMaxOffset
}

func validLayerPlacement(p LayerPlacement) bool {
	return p.Layer != nil && !p.Layer.bounds.Empty() && validLayerPosition(p.At)
}

func validateLayerMask(m *StripMask) error {
	w, h := m.Bounds.Dx(), m.Bounds.Dy()
	if w < 0 || h < 0 || w > layerMaxAxis || h > layerMaxAxis {
		return fmt.Errorf("invalid mask dimensions")
	}
	lastY, lastEnd := int32(-1), int64(0)
	for _, s := range m.Strips {
		end := int64(s.X) + int64(s.Length)
		if s.Y < 0 || int(s.Y) >= h || s.X < 0 || s.Length <= 0 || end > int64(w) ||
			s.Y < lastY || (s.Y == lastY && int64(s.X) < lastEnd) || s.Offset < -1 ||
			(s.Offset >= 0 && int64(s.Offset)+int64(s.Length) > int64(len(m.Alpha))) {
			return fmt.Errorf("invalid or overlapping coverage strip")
		}
		lastY, lastEnd = s.Y, end
	}
	return nil
}

func layerContains(root, target *Layer, seen map[*Layer]bool) bool {
	if root == target {
		return true
	}
	if seen[root] {
		return false
	}
	seen[root] = true
	for _, op := range root.ops {
		if child := op.Child.Layer; child != nil && layerContains(child, target, seen) {
			return true
		}
	}
	return false
}

// SetOperations atomically replaces the layer display list in painter order.
// Coverage storage is copied; callers may reuse their compiling workspaces and
// mutate their original slices. Cycles and malformed coverage are rejected.
func (l *Layer) SetOperations(ops []LayerOperation) error {
	next := make([]retainedOperation, len(ops))
	for i, op := range ops {
		switch {
		case op.Mask != nil && op.Child.Layer == nil:
			if !validLayerPosition(op.At) {
				return fmt.Errorf("invalid mask position")
			}
			if err := validateLayerMask(op.Mask); err != nil {
				return err
			}
			m := *op.Mask
			m.Strips = slices.Clone(m.Strips)
			m.Alpha = slices.Clone(m.Alpha)
			op.Mask = &m
		case op.Mask == nil && validLayerPlacement(op.Child):
			if layerContains(op.Child.Layer, l, make(map[*Layer]bool)) {
				return fmt.Errorf("cyclic layer graph")
			}
		default:
			return fmt.Errorf("a layer operation requires exactly one mask or child")
		}
		next[i] = retainedOperation{LayerOperation: op}
	}
	l.ops = next
	l.dirty = true
	return nil
}

// SetChildPlacement updates a child's integer or fractional translation,
// opacity and/or clip without
// copying mask data or rebuilding the child's pixels. The child identity stays
// fixed; replacing the graph itself requires SetOperations.
func (l *Layer) SetChildPlacement(index int, p LayerPlacement) error {
	if index < 0 || index >= len(l.ops) || !validLayerPlacement(p) || l.ops[index].Child.Layer != p.Layer {
		return fmt.Errorf("invalid existing child placement")
	}
	if l.ops[index].Child != p {
		l.ops[index].Child = p
		l.dirty = true
	}
	return nil
}

// SetPaint updates an existing mask's paint without copying its coverage data.
func (l *Layer) SetPaint(index int, rgb uint32, opacity uint8) error {
	if index < 0 || index >= len(l.ops) || l.ops[index].Mask == nil {
		return fmt.Errorf("invalid paint index")
	}
	rgb &= 0xffffff
	op := &l.ops[index]
	if op.Color != rgb || op.Opacity != opacity {
		op.Color, op.Opacity = rgb, opacity
		l.dirty = true
	}
	return nil
}

func shadowBounds(body image.Rectangle, s LayerShadow) image.Rectangle {
	return body.Inset(-s.Radius).Add(s.Offset)
}

// SetShadow sets an alpha-derived shadow that can extend outside the layer's
// own box. Both the parent viewport and explicit placement clip still apply.
func (l *Layer) SetShadow(s LayerShadow) error {
	if s.Radius < 0 || s.Radius > 128 || !validLayerPosition(s.Offset) {
		return fmt.Errorf("invalid shadow radius or offset")
	}
	if s.Opacity != 0 {
		b := l.bounds.Union(shadowBounds(l.bounds, s))
		if b.Dx() > layerMaxAxis || b.Dy() > layerMaxAxis || int64(b.Dx())*int64(b.Dy()) > layerMaxPixels {
			return fmt.Errorf("shadow exceeds layer limits")
		}
	}
	s.Color &= 0xffffff
	if l.shadow != s {
		l.shadow = s
		l.dirty = true
	}
	return nil
}

// DropCache releases retained pixel and blur buffers without changing content.
// Dropping a nested cache doesn't require discarding the parent's content.
func (l *Layer) DropCache() {
	l.body, l.effect = layerBitmap{}, layerBitmap{}
	l.blurRows, l.blurSums = nil, nil
	l.result = nil
	l.dirty = true
}

// Packed premultiplied scaling rounds every channel independently. Each 8-bit
// channel occupies its own 16-bit lane for the multiplication.
func scaleLayerPixel(c uint32, alpha uint8) uint32 {
	const lanes = uint32(0x00ff00ff)
	rb := (c&lanes)*uint32(alpha) + 0x00800080
	ag := ((c>>8)&lanes)*uint32(alpha) + 0x00800080
	rb += (rb >> 8) & lanes
	ag += (ag >> 8) & lanes
	return ((rb >> 8) & lanes) | ((ag >> 8) & lanes << 8)
}

func layerPremul(rgb uint32, alpha uint8) uint32 {
	return scaleLayerPixel(rgb|0xff000000, alpha)
}

func layerOver(dst, src uint32) uint32 {
	a := uint8(src >> 24)
	if a == 0 {
		return dst
	}
	if a == 255 {
		return src
	}
	// Under the premultiplied invariant each channel sum is <=255, so packed
	// addition cannot carry into the neighboring channel.
	return src + scaleLayerPixel(dst, 255-a)
}

func layerClip(bounds image.Rectangle, enabled bool, clip image.Rectangle) image.Rectangle {
	if enabled {
		return bounds.Intersect(clip)
	}
	return bounds
}

func paintLayerMask(b *layerBitmap, op LayerOperation, mode SIMDMode, stats *LayerFrameStats) {
	if op.Opacity == 0 {
		return
	}
	clip := layerClip(b.bounds, op.ClipEnabled, op.Clip)
	if clip.Empty() {
		return
	}
	w := b.bounds.Dx()
	full := layerPremul(op.Color, op.Opacity)
	for _, s := range op.Mask.Strips {
		y := op.At.Y + int(s.Y)
		if y < clip.Min.Y || y >= clip.Max.Y {
			continue
		}
		x := op.At.X + int(s.X)
		lo, hi := max(x, clip.Min.X), min(x+int(s.Length), clip.Max.X)
		if lo >= hi {
			continue
		}
		start := (y-b.bounds.Min.Y)*w + lo - b.bounds.Min.X
		dst := b.pix[start : start+hi-lo]
		stats.ShapePixels += int64(len(dst))
		switch {
		case s.Offset < 0 && op.Opacity == 255:
			fillSpan(dst, full)
		case s.Offset < 0:
			overLayerUniform(dst, full, mode)
		default:
			a := int(s.Offset) + lo - x
			for i, mask := range op.Mask.Alpha[a : a+hi-lo] {
				if mask != 0 {
					effective := uint8(div255(uint32(mask) * uint32(op.Opacity)))
					dst[i] = layerOver(dst[i], layerPremul(op.Color, effective))
				}
			}
		}
	}
}

// Blit indexed spans into another premultiplied bitmap or an opaque Surface.
// Opacity=255 copies opaque spans directly; transparent gaps are untouched.
func blitLayer(dst *layerBitmap, src *layerBitmap, at image.Point, fx, fy, opacity uint8, clip image.Rectangle, mode SIMDMode, stats *LayerFrameStats) {
	if opacity == 0 {
		return
	}
	if fx != 0 || fy != 0 {
		blitLayerFractional(dst, src, at, fx, fy, opacity, clip, mode, stats)
		return
	}
	show := src.bounds.Add(at).Intersect(clip).Intersect(dst.bounds)
	if show.Empty() {
		return
	}
	dw, sw := dst.bounds.Dx(), src.bounds.Dx()
	for y := show.Min.Y; y < show.Max.Y; y++ {
		sy := y - at.Y - src.bounds.Min.Y
		left, right := show.Min.X-at.X-src.bounds.Min.X, show.Max.X-at.X-src.bounds.Min.X
		for _, run := range src.runs[src.rows[sy]:src.rows[sy+1]] {
			lo, hi := max(left, run.start), min(right, run.end)
			if hi <= lo {
				continue
			}
			srow := src.pix[sy*sw+lo : sy*sw+hi]
			i := (y-dst.bounds.Min.Y)*dw + lo + at.X + src.bounds.Min.X - dst.bounds.Min.X
			drow := dst.pix[i : i+hi-lo]
			stats.CompositePixels += int64(len(srow))
			if run.opaque && opacity == 255 {
				copy(drow, srow)
				stats.CopiedPixels += int64(len(srow))
			} else {
				overLayerPixels(drow, srow, opacity, mode)
			}
		}
	}
}

// LayerFrameStats distinguishes recomputation and presentation work. Counts
// include actual clipped pixel contributions, including overlapping ones.
type LayerFrameStats struct {
	RebuiltLayers, ReusedLayers                int
	ShapePixels, ShadowPixels, CompositePixels int64
	ResampledPixels, CopiedPixels              int64
}

// LayerRenderer composes retained isolated groups into an opaque CPU surface.
// The cache belongs to each Layer, allowing one content node to appear at
// multiple translations with different clips and opacities. A shared
// child is visited once per frame. Use one serialized renderer on a render thread.
type LayerRenderer struct {
	// Mode selects optional exact SIMD acceleration; unavailable modes safely
	// fall back to scalar for the entire frame.
	Mode    SIMDMode
	mode    SIMDMode
	visited map[*Layer]bool
	stats   LayerFrameStats
}

func (r *LayerRenderer) render(l *Layer, retain bool) {
	if r.visited[l] {
		return
	}
	r.visited[l] = true
	dirty := l.dirty || l.result == nil || !retain
	for i := range l.ops {
		op := &l.ops[i]
		p := op.Child
		if p.Layer == nil || p.Opacity == 0 {
			continue
		}
		r.render(p.Layer, retain)
		if op.childRevision != p.Layer.revision {
			dirty = true
			op.childRevision = p.Layer.revision
		}
	}
	if !dirty {
		r.stats.ReusedLayers++
		return
	}
	r.stats.RebuiltLayers++
	l.body.reset(l.bounds)
	for _, op := range l.ops {
		if op.Mask != nil {
			paintLayerMask(&l.body, op.LayerOperation, r.mode, &r.stats)
		} else if p := op.Child; p.Opacity != 0 {
			clip := layerClip(l.bounds, p.ClipEnabled, p.Clip)
			blitLayer(&l.body, p.Layer.result, p.At, p.FractionX, p.FractionY, p.Opacity, clip, r.mode, &r.stats)
		}
	}
	l.body.indexRuns()
	l.result = &l.body
	if l.shadow.Opacity != 0 {
		l.renderLayerShadow(r.mode, &r.stats)
		l.result = &l.effect
	}
	l.dirty = false
	l.revision++
}

// Render repaints the actual output every frame, reusing isolated group pixels
// only when their content and descendant revisions are unchanged. Setting
// retain=false recomputes the same groups for an uncached correctness/perf oracle.
func (r *LayerRenderer) Render(frame *Surface, background uint32, placements []LayerPlacement, retain bool) (LayerFrameStats, error) {
	if frame == nil || frame.W <= 0 || frame.H <= 0 || frame.W > layerMaxAxis || frame.H > layerMaxAxis ||
		int64(frame.W)*int64(frame.H) > layerMaxPixels || len(frame.Pixels) != frame.W*frame.H {
		return LayerFrameStats{}, fmt.Errorf("invalid frame dimensions")
	}
	for _, p := range placements {
		if !validLayerPlacement(p) {
			return LayerFrameStats{}, fmt.Errorf("invalid root placement")
		}
	}
	if r.visited == nil {
		r.visited = make(map[*Layer]bool)
	} else {
		clear(r.visited)
	}
	// Do not retain removed layer identities between frames.
	defer clear(r.visited)
	r.stats = LayerFrameStats{}
	r.mode = Scalar
	if supportsSIMD(r.Mode) {
		r.mode = r.Mode
	}
	frame.Clear(background)
	bounds := image.Rect(0, 0, frame.W, frame.H)
	dst := layerBitmap{bounds: bounds, pix: frame.Pixels}
	for _, p := range placements {
		if p.Opacity == 0 {
			continue
		}
		clip := layerClip(bounds, p.ClipEnabled, p.Clip)
		if clip.Empty() {
			continue
		}
		r.render(p.Layer, retain)
		blitLayer(&dst, p.Layer.result, p.At, p.FractionX, p.FractionY, p.Opacity, clip, r.mode, &r.stats)
	}
	return r.stats, nil
}
