package gpuraster

import (
	"fmt"
	"math"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

// Quadratic is one closed-outline quadratic Bézier in em-space. Straight
// segments use their midpoint as C. Coordinates use the UI's y-down convention.
type Quadratic struct{ A, C, B ownraster.Point }

// GlyphOutline is one already shaped glyph's outline; text shaping and
// font hinting belong to the caller. Contours must be closed and directed.
type GlyphOutline struct{ Curves []Quadratic }

// Affine maps glyph-local em coordinates to device pixels.
type Affine struct{ XX, XY, YX, YY, X, Y float64 }

// GlyphDraw associates a cached glyph ID with a device transform and paint.
type GlyphDraw struct {
	Glyph     int
	Transform Affine
	Color     uint32
	Opacity   uint8
	Rule      ownraster.FillRule
}

// GlyphKernel selects an experimental coverage strategy. Scanline is the
// measured default on the software GL test host; physical GPUs need profiling.
type GlyphKernel uint8

const (
	// GlyphScanline shares exact screen-row coverage across tile pixels.
	GlyphScanline GlyphKernel = iota
	// GlyphSharedScanline additionally shares transformed curves in workgroups.
	GlyphSharedScanline
	// GlyphClassified uses conservative local pixel/curve rejection.
	GlyphClassified
	// GlyphNaive evaluates each device sample against local em-space bands.
	GlyphNaive
)

// GlyphStats records one-time cache bytes and per-frame geometry upload
// bytes, excluding output texture storage.
type GlyphStats struct {
	Glyphs, Curves, Bands, BandReferences, CacheBytes int
	Instances, TileReferences, FrameUploadBytes       int
	BlendLUTBytes                                     int
}

type cachedGlyph struct {
	Bounds                  [4]float64
	BandOffset, BandCount   uint32
	CurveOffset, CurveCount uint32
	Pad                     [4]uint32
}
type cachedCurve struct {
	A, C, B    ownraster.Point
	MinX, MaxX float64
}
type glyphBand struct{ Offset, Count uint32 }

// GlyphCache stores persistent y-monotone quadratics and conservative
// horizontal band references in em coordinates. It is immutable after creation.
type GlyphCache struct {
	curves  []cachedCurve
	glyphs  []cachedGlyph
	bands   []glyphBand
	indices []uint32
	stats   GlyphStats
}

func glyphMid(a, b ownraster.Point, t float64) ownraster.Point {
	return ownraster.Point{X: a.X + (b.X-a.X)*t, Y: a.Y + (b.Y-a.Y)*t}
}
func splitCurve(q Quadratic, t float64) (Quadratic, Quadratic) {
	a, b := glyphMid(q.A, q.C, t), glyphMid(q.C, q.B, t)
	mid := glyphMid(a, b, t)
	return Quadratic{q.A, a, mid}, Quadratic{mid, b, q.B}
}
func boundedPoint(p ownraster.Point) bool {
	return !math.IsNaN(p.X) && !math.IsNaN(p.Y) && !math.IsInf(p.X, 0) && !math.IsInf(p.Y, 0) && math.Abs(p.X) <= 1e4 && math.Abs(p.Y) <= 1e4
}

// NewGlyphCache splits quadratic x/y-extrema once and creates per-glyph
// horizontal bands. Their entries are sorted from right to left by maximum
// x control-point extent, which permits early exit for a positive-x ray.
// Band overlap at shared boundaries follows conservative inclusive bounds.
func NewGlyphCache(outlines []GlyphOutline, bandsPerGlyph int) (*GlyphCache, error) {
	if bandsPerGlyph < 1 || bandsPerGlyph > 64 || len(outlines) > 65535 {
		return nil, fmt.Errorf("invalid glyph cache size")
	}
	cache := &GlyphCache{}
	for _, outline := range outlines {
		if len(outline.Curves) > 65535 {
			return nil, fmt.Errorf("glyph outline too complex")
		}
		x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		begin := len(cache.curves)
		add := func(q Quadratic) {
			// Horizontal segments do not contribute to winding but are needed
			// to conservatively identify pixels that straddle the outline.
			minX, maxX := min(q.A.X, q.C.X, q.B.X), max(q.A.X, q.C.X, q.B.X)
			cache.curves = append(cache.curves, cachedCurve{q.A, q.C, q.B, minX, maxX})
		}
		addTight := func(q Quadratic) {
			den := q.A.X - 2*q.C.X + q.B.X
			if den != 0 {
				t := (q.A.X - q.C.X) / den
				if t > 0 && t < 1 {
					l, r := splitCurve(q, t)
					add(l)
					add(r)
					return
				}
			}
			add(q)
		}
		for _, q := range outline.Curves {
			for _, p := range []ownraster.Point{q.A, q.C, q.B} {
				if !boundedPoint(p) {
					return nil, fmt.Errorf("invalid glyph control point")
				}
				x0, y0, x1, y1 = min(x0, p.X), min(y0, p.Y), max(x1, p.X), max(y1, p.Y)
			}
			den := q.A.Y - 2*q.C.Y + q.B.Y
			if den != 0 {
				t := (q.A.Y - q.C.Y) / den
				if t > 0 && t < 1 {
					l, r := splitCurve(q, t)
					addTight(l)
					addTight(r)
					continue
				}
			}
			addTight(q)
		}
		if len(cache.curves) == begin || y1 <= y0 || x1 <= x0 {
			cache.glyphs = append(cache.glyphs, cachedGlyph{})
			continue
		}
		glyph := cachedGlyph{Bounds: [4]float64{x0, y0, x1, y1}, BandOffset: uint32(len(cache.bands)), BandCount: uint32(bandsPerGlyph), CurveOffset: uint32(begin), CurveCount: uint32(len(cache.curves) - begin)}
		cache.glyphs = append(cache.glyphs, glyph)
		for b := 0; b < bandsPerGlyph; b++ {
			lo := y0 + (y1-y0)*float64(b)/float64(bandsPerGlyph)
			hi := y0 + (y1-y0)*float64(b+1)/float64(bandsPerGlyph)
			// Relative epsilon ensures shared endpoints are conservatively included.
			eps := (y1 - y0) * 1e-10
			band := glyphBand{Offset: uint32(len(cache.indices))}
			for i := begin; i < len(cache.curves); i++ {
				c := cache.curves[i]
				if max(c.A.Y, c.B.Y, c.C.Y) >= lo-eps && min(c.A.Y, c.B.Y, c.C.Y) <= hi+eps {
					cache.indices = append(cache.indices, uint32(i))
					band.Count++
				}
			}
			// Bands are typically tiny. Sorting once at cache creation lets
			// the shader skip all remaining curves after the ray endpoint.
			ids := cache.indices[band.Offset:]
			for i := 1; i < len(ids); i++ {
				j := i
				for j > 0 && cache.curves[ids[j-1]].MaxX < cache.curves[ids[j]].MaxX {
					ids[j-1], ids[j] = ids[j], ids[j-1]
					j--
				}
			}
			cache.bands = append(cache.bands, band)
		}
	}
	cache.stats = GlyphStats{Glyphs: len(cache.glyphs), Curves: len(cache.curves), Bands: len(cache.bands), BandReferences: len(cache.indices)}
	cache.stats.CacheBytes = len(cache.glyphs)*64 + len(cache.curves)*64 + len(cache.bands)*8 + len(cache.indices)*4
	return cache, nil
}

// Stats reports the atlas's one-time upload size.
func (c *GlyphCache) Stats() GlyphStats { return c.stats }

type packedGlyphInstance struct {
	Inverse                         [4]float64
	Forward                         [4]float64
	Origin                          [2]float64
	Glyph, RuleOpacity, Color, Pad0 uint32
	Bounds                          [4]int32
	Pad                             [4]uint32
}
type glyphFrame struct {
	instances          []packedGlyphInstance
	tiles              []tile
	references, cursor []uint32
}

// Apply transforms an em-space point into device coordinates.
func (a Affine) Apply(p ownraster.Point) ownraster.Point {
	return ownraster.Point{X: a.XX*p.X + a.XY*p.Y + a.X, Y: a.YX*p.X + a.YY*p.Y + a.Y}
}
func inverse(a Affine) ([4]float64, error) {
	for _, v := range []float64{a.XX, a.XY, a.YX, a.YY, a.X, a.Y} {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1e9 {
			return [4]float64{}, fmt.Errorf("invalid glyph transform")
		}
	}
	det := a.XX*a.YY - a.XY*a.YX
	if math.Abs(det) < 1e-12 {
		return [4]float64{}, fmt.Errorf("singular glyph transform")
	}
	return [4]float64{a.YY / det, -a.XY / det, -a.YX / det, a.XX / det}, nil
}
func (c *GlyphCache) packFrame(f *glyphFrame, w, h int, draws []GlyphDraw) (GlyphStats, error) {
	cols, rows := (w+7)/8, (h+7)/8
	count := cols * rows
	if cap(f.tiles) < count {
		f.tiles = make([]tile, count)
		f.cursor = make([]uint32, count)
	} else {
		f.tiles = f.tiles[:count]
		f.cursor = f.cursor[:count]
		clear(f.tiles)
	}
	f.instances = f.instances[:0]
	for _, d := range draws {
		if d.Glyph < 0 || d.Glyph >= len(c.glyphs) || d.Rule > ownraster.EvenOdd {
			return GlyphStats{}, fmt.Errorf("invalid glyph instance")
		}
		b := c.glyphs[d.Glyph]
		if b.BandCount == 0 || d.Opacity == 0 {
			continue
		}
		inv, e := inverse(d.Transform)
		if e != nil {
			return GlyphStats{}, e
		}
		bounds := b.Bounds
		x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, x := range []float64{bounds[0], bounds[2]} {
			for _, y := range []float64{bounds[1], bounds[3]} {
				p := d.Transform.Apply(ownraster.Point{X: x, Y: y})
				x0, y0, x1, y1 = min(x0, p.X), min(y0, p.Y), max(x1, p.X), max(y1, p.Y)
			}
		}
		clip := [4]int32{int32(max(0, min(float64(w), math.Floor(x0)))), int32(max(0, min(float64(h), math.Floor(y0)))), int32(max(0, min(float64(w), math.Ceil(x1)))), int32(max(0, min(float64(h), math.Ceil(y1))))}
		if clip[0] >= clip[2] || clip[1] >= clip[3] {
			continue
		}
		f.instances = append(f.instances, packedGlyphInstance{Inverse: inv, Forward: [4]float64{d.Transform.XX, d.Transform.XY, d.Transform.YX, d.Transform.YY}, Origin: [2]float64{d.Transform.X, d.Transform.Y}, Glyph: uint32(d.Glyph), RuleOpacity: uint32(d.Rule) | uint32(d.Opacity)<<8, Color: d.Color, Bounds: clip})
	}
	for _, d := range f.instances {
		b := d.Bounds
		for y := int(b[1]) / 8; y < int(b[3]+7)/8; y++ {
			for x := int(b[0]) / 8; x < int(b[2]+7)/8; x++ {
				f.tiles[y*cols+x].Count++
			}
		}
	}
	total := uint64(0)
	for i := range f.tiles {
		if total+uint64(f.tiles[i].Count) > 32*1024*1024 {
			return GlyphStats{}, fmt.Errorf("glyph tile budget exhausted")
		}
		f.tiles[i].Offset = uint32(total)
		f.cursor[i] = uint32(total)
		total += uint64(f.tiles[i].Count)
	}
	if uint64(cap(f.references)) < total {
		f.references = make([]uint32, total)
	} else {
		f.references = f.references[:total]
	}
	for id, d := range f.instances {
		b := d.Bounds
		for y := int(b[1]) / 8; y < int(b[3]+7)/8; y++ {
			for x := int(b[0]) / 8; x < int(b[2]+7)/8; x++ {
				i := y*cols + x
				f.references[f.cursor[i]] = uint32(id)
				f.cursor[i]++
			}
		}
	}
	stats := c.stats
	stats.Instances, stats.TileReferences = len(f.instances), len(f.references)
	stats.FrameUploadBytes = len(f.instances)*128 + len(f.tiles)*8 + len(f.references)*4
	return stats, nil
}
