package ownraster

import (
	"fmt"
	"image"
	"math"
	"slices"
)

// PixelSpan is an already integrated, device-aligned source-over paint run.
// Its coverage includes shape antialiasing and optional layer opacity.
type PixelSpan struct {
	Rect  image.Rectangle
	Color uint32
	Alpha uint8
}

// MaskPaint maps a crop of an immutable grayscale or premultiplied color glyph onto an affine quad.
// P0 is the top-left destination corner, P1 the top-right, and P3 bottom-left.
// Glyph selects linear-light coverage composition; icons use ordinary RGB
// source-over so shape/icon paint colors remain consistent.
type MaskPaint struct {
	Mask       *Mask
	Src        Rect
	P0, P1, P3 Point
	Color      uint32
	Opacity    uint8
	Glyph      bool
	PPEM       float64
}

type frozenSpans struct{ runs []PixelSpan }
type retainedDraw struct {
	bounds     image.Rectangle
	start, end int
	mask       MaskPaint
	frozen     *frozenSpans
}

// DisplayList is an immutable compiled group with device-space shape runs
// and retained mask references. It can be reused across presentation frames.
type DisplayList struct{ ops []retainedDraw }
type canvasPlan struct {
	ops   []retainedDraw
	spans []PixelSpan
	bins  [][]int
}

const canvasTile = 64

// CanvasStats reports the work actually replayed and presented by a retained
// CPU canvas. Dirty rectangles belong to the current frame.
type CanvasStats struct {
	Dirty                []image.Rectangle
	Pixels, Tiles, Draws int
	Full                 bool
}

// RetainedCanvas owns the native CPU pixel buffer independently of SDL and
// third-party paint engines. Painter-ordered immutable commands are binned
// into disjoint tiles; only changed tiles are cleared and replayed. The
// renderer owns the canvas on its presentation thread.
type RetainedCanvas struct {
	Surface          *Surface
	prev, cur        canvasPlan
	valid            bool
	mode             SIMDMode
	glyph            GlyphBlender
	translations     map[translatedMaskKey]*Mask
	translationBytes int
	dirty            []image.Rectangle
}

// NewRetainedCanvas allocates the render-owned framebuffer and tile plan.
func NewRetainedCanvas(w, h int) (*RetainedCanvas, error) {
	if w <= 0 || h <= 0 || w > 16384 || h > 16384 || int64(w)*int64(h) > 32<<20 {
		return nil, fmt.Errorf("invalid raster canvas %dx%d", w, h)
	}
	modes := AvailableSIMD()
	return &RetainedCanvas{Surface: New(w, h), mode: modes[len(modes)-1]}, nil
}

// Begin starts a new display list while preserving the previous presentation.
func (c *RetainedCanvas) Begin() {
	clear(c.cur.ops)
	c.cur.ops = c.cur.ops[:0]
	c.cur.spans = c.cur.spans[:0]
	for i := range c.cur.bins {
		c.cur.bins[i] = c.cur.bins[i][:0]
	}
	c.dirty = c.dirty[:0]
}
func (c *RetainedCanvas) bounds() image.Rectangle { return image.Rect(0, 0, c.Surface.W, c.Surface.H) }

// AddSpans snapshots a single shape's disjoint coverage runs.
func (c *RetainedCanvas) AddSpans(spans []PixelSpan) {
	start := len(c.cur.spans)
	var bounds image.Rectangle
	for _, p := range spans {
		p.Rect = p.Rect.Intersect(c.bounds())
		if p.Alpha == 0 || p.Rect.Empty() {
			continue
		}
		c.cur.spans = append(c.cur.spans, p)
		bounds = bounds.Union(p.Rect)
	}
	if len(c.cur.spans) > start {
		c.cur.ops = append(c.cur.ops, retainedDraw{bounds: bounds, start: start, end: len(c.cur.spans)})
	}
}
func maskBounds(p MaskPaint, clip image.Rectangle) image.Rectangle {
	x4, y4 := p.P1.X+p.P3.X-p.P0.X, p.P1.Y+p.P3.Y-p.P0.Y
	l, t := min(p.P0.X, p.P1.X, p.P3.X, x4), min(p.P0.Y, p.P1.Y, p.P3.Y, y4)
	r, b := max(p.P0.X, p.P1.X, p.P3.X, x4), max(p.P0.Y, p.P1.Y, p.P3.Y, y4)
	for _, v := range []float64{l, t, r, b} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return image.Rectangle{}
		}
	}
	l, t = max(float64(clip.Min.X), l), max(float64(clip.Min.Y), t)
	r, b = min(float64(clip.Max.X), r), min(float64(clip.Max.Y), b)
	if r <= l || b <= t {
		return image.Rectangle{}
	}
	return image.Rect(int(math.Floor(l)), int(math.Floor(t)), int(math.Ceil(r)), int(math.Ceil(b)))
}

// AddMask retains the mask pointer for the life of the display list, including
// cached previous frames. Evicting a raster-cache entry cannot invalidate it.
func (c *RetainedCanvas) AddMask(p MaskPaint) error {
	if p.Mask == nil || p.Opacity == 0 {
		return nil
	}
	if p.Src.X < 0 || p.Src.Y < 0 || p.Src.W <= 0 || p.Src.H <= 0 ||
		p.Src.X+p.Src.W > float64(p.Mask.W)+1e-6 || p.Src.Y+p.Src.H > float64(p.Mask.H)+1e-6 {
		return fmt.Errorf("invalid mask crop")
	}
	b := maskBounds(p, c.bounds())
	if b.Empty() {
		return nil
	}
	c.cur.ops = append(c.cur.ops, retainedDraw{bounds: b, mask: p})
	return nil
}
func (c *RetainedCanvas) bin(p *canvasPlan) {
	cols, rows := (c.Surface.W+canvasTile-1)/canvasTile, (c.Surface.H+canvasTile-1)/canvasTile
	if len(p.bins) != cols*rows {
		p.bins = make([][]int, cols*rows)
	} else {
		for i := range p.bins {
			p.bins[i] = p.bins[i][:0]
		}
	}
	for i, op := range p.ops {
		r := op.bounds
		for y := r.Min.Y / canvasTile; y <= (r.Max.Y-1)/canvasTile; y++ {
			for x := r.Min.X / canvasTile; x <= (r.Max.X-1)/canvasTile; x++ {
				p.bins[y*cols+x] = append(p.bins[y*cols+x], i)
			}
		}
	}
}
func opSpans(p *canvasPlan, o retainedDraw) []PixelSpan {
	if o.frozen != nil {
		return o.frozen.runs
	}
	return p.spans[o.start:o.end]
}

// Freeze snapshots the currently built display list. Shape runs are copied
// once; mask pointers are already immutable and independently retained.
func (c *RetainedCanvas) Freeze() *DisplayList {
	ops := append([]retainedDraw(nil), c.cur.ops...)
	for i := range ops {
		op := &ops[i]
		if op.mask.Mask == nil && op.frozen == nil {
			op.frozen = &frozenSpans{runs: append([]PixelSpan(nil), c.cur.spans[op.start:op.end]...)}
			op.start, op.end = 0, 0
		}
	}
	return &DisplayList{ops: ops}
}

// AppendFrozen adds immutable static commands without rebuilding or copying
// their coverage geometry. Subsequent frames can compare identical pointers.
func (c *RetainedCanvas) AppendFrozen(list *DisplayList) {
	if list != nil {
		c.cur.ops = append(c.cur.ops, list.ops...)
	}
}

func sameCanvasOp(a, b *canvasPlan, i, j int) bool {
	x, y := a.ops[i], b.ops[j]
	if x.bounds != y.bounds || x.mask != y.mask {
		return false
	}
	if x.frozen != nil && x.frozen == y.frozen {
		return true
	}
	return slices.Equal(opSpans(a, x), opSpans(b, y))
}
func (c *RetainedCanvas) clearRegion(clip image.Rectangle) {
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		BlendUniform(c.Surface.Pixels[y*c.Surface.W+clip.Min.X:y*c.Surface.W+clip.Max.X], 0, 255, c.mode)
	}
}
func (c *RetainedCanvas) paint(op retainedDraw, p *canvasPlan, clip image.Rectangle) {
	if op.mask.Mask != nil {
		c.paintMask(op.mask, op.bounds.Intersect(clip))
		return
	}
	for _, s := range opSpans(p, op) {
		r := s.Rect.Intersect(clip)
		if r.Empty() {
			continue
		}
		for y := r.Min.Y; y < r.Max.Y; y++ {
			BlendUniform(c.Surface.Pixels[y*c.Surface.W+r.Min.X:y*c.Surface.W+r.Max.X], s.Color, s.Alpha, c.mode)
		}
	}
}
func (c *RetainedCanvas) renderRegion(clip image.Rectangle, indices []int) int {
	if len(indices) == 0 || !opaqueCover(&c.cur, c.cur.ops[indices[0]], clip) {
		c.clearRegion(clip)
	}
	for _, i := range indices {
		c.paint(c.cur.ops[i], &c.cur, clip)
	}
	return len(indices)
}

// Render replays the current painter-ordered display list into only changed
// tiles. A large change switches to one full repaint. The result contains
// disjoint regions that can be uploaded without touching unchanged pixels.
func (c *RetainedCanvas) Render() CanvasStats {
	c.bin(&c.cur)
	cols, rows := (c.Surface.W+canvasTile-1)/canvasTile, (c.Surface.H+canvasTile-1)/canvasTile
	st := CanvasStats{}
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			i := y*cols + x
			cur := c.cur.bins[i]
			same := c.valid && len(c.prev.bins[i]) == len(cur)
			if same {
				for at, j := range cur {
					if !sameCanvasOp(&c.prev, &c.cur, c.prev.bins[i][at], j) {
						same = false
						break
					}
				}
			}
			if same {
				continue
			}
			r := image.Rect(x*canvasTile, y*canvasTile, min((x+1)*canvasTile, c.Surface.W), min((y+1)*canvasTile, c.Surface.H))
			c.dirty = append(c.dirty, r)
			st.Pixels += r.Dx() * r.Dy()
		}
	}
	st.Tiles = len(c.dirty)
	if st.Pixels*100 >= c.Surface.W*c.Surface.H*70 {
		st.Full = true
		st.Pixels = c.Surface.W * c.Surface.H
		full := c.bounds()
		if len(c.cur.ops) == 0 || !opaqueCover(&c.cur, c.cur.ops[0], full) {
			c.clearRegion(full)
		}
		for _, op := range c.cur.ops {
			c.paint(op, &c.cur, full)
			st.Draws++
		}
		c.dirty = append(c.dirty[:0], full)
	} else {
		c.dirty = mergeDirtyRects(c.dirty)
		for _, r := range c.dirty {
			if r.Dx() <= canvasTile && r.Dy() <= canvasTile {
				st.Draws += c.renderRegion(r, c.cur.bins[(r.Min.Y/canvasTile)*cols+r.Min.X/canvasTile])
				continue
			}
			// Replay contiguous dirty tile runs as one rectangle, avoiding
			// repeated mask sampling and shape span traversal at tile edges.
			if len(c.cur.ops) == 0 || !opaqueCover(&c.cur, c.cur.ops[0], r) {
				c.clearRegion(r)
			}
			for _, op := range c.cur.ops {
				if op.bounds.Overlaps(r) {
					c.paint(op, &c.cur, r)
					st.Draws++
				}
			}
		}
	}
	c.prev, c.cur = c.cur, c.prev
	c.valid = true
	st.Dirty = c.dirty
	return st
}

func opaqueCover(p *canvasPlan, op retainedDraw, clip image.Rectangle) bool {
	if op.mask.Mask != nil {
		return false
	}
	spans := opSpans(p, op)
	return len(spans) == 1 && spans[0].Alpha == 255 && spans[0].Rect.Intersect(clip) == clip
}

// Merge adjacent dirty tile uploads without increasing the uploaded area.
func mergeDirtyRects(rects []image.Rectangle) []image.Rectangle {
	if len(rects) < 2 {
		return rects
	}
	n := 0
	for _, r := range rects {
		if n > 0 && rects[n-1].Min.Y == r.Min.Y && rects[n-1].Max.Y == r.Max.Y && rects[n-1].Max.X == r.Min.X {
			rects[n-1].Max.X = r.Max.X
		} else {
			rects[n] = r
			n++
		}
	}
	type xspan struct{ lo, hi int }
	last := make(map[xspan]int)
	m := 0
	for _, r := range rects[:n] {
		k := xspan{r.Min.X, r.Max.X}
		if i, ok := last[k]; ok && rects[i].Max.Y == r.Min.Y {
			rects[i].Max.Y = r.Max.Y
		} else {
			rects[m] = r
			last[k] = m
			m++
		}
	}
	return rects[:m]
}

type translatedMaskKey struct {
	mask   *Mask
	crop   image.Rectangle
	fx, fy uint8
}

const translationByteLimit = 8 << 20
const translationEntryLimit = 4096

func (c *RetainedCanvas) translatedMask(key translatedMaskKey) *Mask {
	if m := c.translations[key]; m != nil {
		return m
	}
	sw, sh := key.crop.Dx(), key.crop.Dy()
	w, h := sw, sh
	if key.fx != 0 {
		w++
	}
	if key.fy != 0 {
		h++
	}
	alpha := make([]uint8, w*h)
	fx, fy := uint32(key.fx), uint32(key.fy)
	at := func(x, y int) uint32 {
		if x < 0 || x >= sw || y < 0 || y >= sh {
			return 0
		}
		return uint32(key.mask.Alpha[(key.crop.Min.Y+y)*key.mask.W+key.crop.Min.X+x])
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			// Area-conserving translation of integrated source coverage.
			// No RGB resampling or inverse matrix per destination pixel.
			t := at(x, y)*(256-fx) + at(x-1, y)*fx
			b := at(x, y-1)*(256-fx) + at(x-1, y-1)*fx
			alpha[y*w+x] = uint8((t*(256-fy) + b*fy + 32768) >> 16)
		}
	}
	m := NewMask(w, h, alpha)
	cost := m.StorageBytes()
	if cost <= translationByteLimit {
		if c.translations == nil {
			c.translations = make(map[translatedMaskKey]*Mask)
		}
		if len(c.translations) >= translationEntryLimit || c.translationBytes+cost > translationByteLimit {
			clear(c.translations)
			c.translationBytes = 0
		}
		c.translations[key] = m
		c.translationBytes += cost
	}
	return m
}

func (c *RetainedCanvas) paintAlignedMask(p MaskPaint, m *Mask, x, y int, clip image.Rectangle) {
	if p.Opacity == 255 && p.Glyph {
		c.Surface.PaintGlyphMaskAtSize(x, y, m, p.Color, clip, &c.glyph, p.PPEM)
		return
	}
	if p.Opacity == 255 && !p.Glyph {
		c.Surface.PaintMask(x, y, m, p.Color, clip)
		return
	}
	for _, span := range m.spans {
		yy := y + span.y
		if yy < clip.Min.Y || yy >= clip.Max.Y {
			continue
		}
		l, r := max(clip.Min.X, x+span.lo), min(clip.Max.X, x+span.hi)
		if l >= r {
			continue
		}
		dst := c.Surface.Pixels[yy*c.Surface.W+l : yy*c.Surface.W+r]
		src := m.Alpha[span.y*m.W+l-x : span.y*m.W+r-x]
		if p.Glyph {
			for i, a := range src {
				v := uint8(div255(uint32(a) * uint32(p.Opacity)))
				dst[i] = BlendGlyphRGB(dst[i], p.Color, v, v, v)
			}
		} else {
			BlendCoverage(dst, src, p.Color, p.Opacity, c.mode)
		}
	}
}

func (c *RetainedCanvas) paintMask(p MaskPaint, clip image.Rectangle) {
	if clip.Empty() {
		return
	}
	if p.Mask.IsColor() {
		c.paintColor(p, clip)
		return
	}
	dx, dy := p.P1.X-p.P0.X, p.P1.Y-p.P0.Y
	ex, ey := p.P3.X-p.P0.X, p.P3.Y-p.P0.Y
	// The common UI animation is a 1:1 translation. Cache phase-filtered
	// alpha masks at 1/256 device-pixel precision.
	if dy == 0 && ex == 0 && math.Abs(dx-p.Src.W) < 1e-5 && math.Abs(ey-p.Src.H) < 1e-5 &&
		integer(p.Src.X) && integer(p.Src.Y) && integer(p.Src.W) && integer(p.Src.H) {
		tx, ty := math.Round(p.P0.X*256)/256, math.Round(p.P0.Y*256)/256
		ix, iy := int(math.Floor(tx)), int(math.Floor(ty))
		fx, fy := uint8(math.Round((tx-float64(ix))*256)), uint8(math.Round((ty-float64(iy))*256))
		if fx == 0 && fy == 0 {
			c.paintAlignedMask(p, p.Mask, ix-int(p.Src.X), iy-int(p.Src.Y), clip)
			return
		}
		crop := image.Rect(int(p.Src.X), int(p.Src.Y), int(p.Src.X+p.Src.W), int(p.Src.Y+p.Src.H))
		mask := c.translatedMask(translatedMaskKey{mask: p.Mask, crop: crop, fx: fx, fy: fy})
		c.paintAlignedMask(p, mask, ix, iy, clip)
		return
	}
	det := dx*ey - dy*ex
	if math.Abs(det) < 1e-12 {
		return
	}
	// Inverse affine sampling is only needed for animated or fractionally
	// clipped glyphs/icons. Mask pixels are centered at integer+.5; outside
	// the crop is transparent. Bilinear reconstructs coverage rather than
	// resampling already composited RGB pixels.
	sample := func(px, py float64) float64 {
		x, y := px-p.P0.X, py-p.P0.Y
		u, v := (x*ey-y*ex)/det, (y*dx-x*dy)/det
		if u < 0 || u >= 1 || v < 0 || v >= 1 {
			return 0
		}
		sx, sy := p.Src.X+u*p.Src.W-.5, p.Src.Y+v*p.Src.H-.5
		ix, iy := int(math.Floor(sx)), int(math.Floor(sy))
		fx, fy := sx-float64(ix), sy-float64(iy)
		at := func(x, y int) float64 {
			if x < 0 || y < 0 || x >= p.Mask.W || y >= p.Mask.H {
				return 0
			}
			return float64(p.Mask.Alpha[y*p.Mask.W+x])
		}
		return (at(ix, iy)*(1-fx)+at(ix+1, iy)*fx)*(1-fy) + (at(ix, iy+1)*(1-fx)+at(ix+1, iy+1)*fx)*fy
	}
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		for x := clip.Min.X; x < clip.Max.X; x++ {
			// Sample four quarter-pixel points. This also integrates the
			// transformed crop boundary rather than dropping half-covered pixels.
			a := 0.0
			for _, oy := range []float64{.25, .75} {
				for _, ox := range []float64{.25, .75} {
					a += sample(float64(x)+ox, float64(y)+oy)
				}
			}
			alpha := uint8(math.Round(a * .25 * float64(p.Opacity) / 255))
			if alpha == 0 {
				continue
			}
			i := y*c.Surface.W + x
			if p.Glyph {
				c.Surface.Pixels[i] = BlendGlyphRGB(c.Surface.Pixels[i], p.Color, alpha, alpha, alpha)
			} else {
				c.Surface.Pixels[i] = blend(c.Surface.Pixels[i], p.Color, alpha)
			}
		}
	}
}
