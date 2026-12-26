package rendergeo

import (
	"image"
	"math"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

type coverageKey struct {
	x, y, w, h, r, border float64
	clip                  image.Rectangle
}

// CoverageBatch borrows render-owned coverage until the next cache call.
// Cached coverage is origin-relative; Offset maps it into device pixels.
type CoverageBatch struct {
	Runs    []ownraster.CoverageRect
	Offset  image.Point
	Clipped bool
}

// CoverageCache keeps the production rounded coverage algorithm independent
// of native ABI and painter colors. Reuse only from the renderer thread.
type CoverageCache struct {
	scratch     ownraster.CoverageScratch
	runs        []ownraster.CoverageRect
	cache       map[coverageKey][]ownraster.CoverageRect
	cachedRects int
	aligned     [1]ownraster.CoverageRect
}

const maxCoverageEntries = 512
const maxCoverageRects = 65536

// ValidCoverage checks geometry before float-to-pixel conversion.
func ValidCoverage(b ownraster.Rect, r, width float64) bool {
	for _, v := range []float64{b.X, b.Y, b.W, b.H, r, width} {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1<<30 {
			return false
		}
	}
	return b.W > 0 && b.H > 0 && width >= 0
}

// Static compiles or reuses phase-exact coverage for an axis-aligned shape.
// The common opaque rectangle case uses one inline record and no heap work.
func (c *CoverageCache) Static(b ownraster.Rect, r, width float64, clip image.Rectangle) CoverageBatch {
	if !ValidCoverage(b, r, width) {
		return CoverageBatch{}
	}
	r = max(0, min(r, b.W/2, b.H/2))
	minX, minY, maxX, maxY := int(math.Floor(b.X)), int(math.Floor(b.Y)), int(math.Ceil(b.X+b.W)), int(math.Ceil(b.Y+b.H))
	extent := image.Rect(minX, minY, maxX, maxY)
	visible := extent.Intersect(clip)
	batch := CoverageBatch{Clipped: visible != extent}
	if visible.Empty() {
		return batch
	}
	if width == 0 && r == 0 && b.X == float64(minX) && b.Y == float64(minY) && b.X+b.W == float64(maxX) && b.Y+b.H == float64(maxY) {
		c.aligned[0] = ownraster.CoverageRect{Rect: visible, Outer: 255}
		batch.Runs = c.aligned[:]
		return batch
	}
	batch.Offset = extent.Min
	relclip := visible.Sub(batch.Offset)
	x, y := b.X-float64(minX), b.Y-float64(minY)
	key := coverageKey{x: x, y: y, w: b.W, h: b.H, r: r, border: width, clip: relclip}
	if found, ok := c.cache[key]; ok {
		batch.Runs = found
		return batch
	}
	c.runs = c.scratch.RoundedCoverage(c.runs, ownraster.Rect{X: x, Y: y, W: b.W, H: b.H}, r, width, ownraster.ShapeTransform{Scale: 1}, relclip)
	batch.Runs = c.runs
	if len(c.runs) <= maxCoverageRects {
		if c.cache == nil {
			c.cache = make(map[coverageKey][]ownraster.CoverageRect)
		}
		if len(c.cache) >= maxCoverageEntries || c.cachedRects+len(c.runs) > maxCoverageRects {
			clear(c.cache)
			c.cachedRects = 0
		}
		copyRuns := append([]ownraster.CoverageRect(nil), c.runs...)
		c.cache[key] = copyRuns
		c.cachedRects += len(copyRuns)
	}
	return batch
}

// Transformed re-integrates fractional motion, rotation and scaling rather
// than stretching the previous pixels; results borrow scratch storage.
func (c *CoverageCache) Transformed(b ownraster.Rect, r, width float64, tr ownraster.ShapeTransform, clip image.Rectangle) CoverageBatch {
	if !ValidCoverage(b, r, width) {
		return CoverageBatch{}
	}
	r = max(0, min(r, b.W/2, b.H/2))
	c.runs = c.scratch.RoundedCoverage(c.runs, b, r, width, tr, clip)
	return CoverageBatch{Runs: c.runs}
}

// CoveredColor combines disjoint ring/fill contributions before source-over.
// A transparent interior never receives color from a fill.
func CoveredColor(outer, inner uint8, stroke, bg uint32) (uint32, uint8) {
	if outer == 0 {
		return 0, 0
	}
	if inner == 0 {
		return stroke, outer
	}
	if bg == 0 {
		return stroke, outer - inner
	}
	if inner == outer {
		return bg, outer
	}
	mix := func(shift uint) uint32 {
		o, i := uint32(outer), uint32(inner)
		s, b := (stroke>>shift)&255, (bg>>shift)&255
		return (s*(o-i) + b*i + o/2) / o
	}
	return mix(16)<<16 | mix(8)<<8 | mix(0), outer
}
