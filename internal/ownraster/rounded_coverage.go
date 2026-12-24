package ownraster

import (
	"image"
	"math"
	"slices"
)

// ShapeTransform maps a rounded rectangle to device coordinates using uniform
// scale, rotation about Center, and translation. Scale must be nonnegative.
type ShapeTransform struct {
	Center             Point
	X, Y, Scale, Angle float64
}

// CoverageRect represents a run of device pixels with the same area coverage.
// Inner is the inset coverage of a bordered shape; it never exceeds Outer.
// Runs are disjoint, so a translucent outline is composited exactly once.
type CoverageRect struct {
	Rect         image.Rectangle
	Outer, Inner uint8
}

type coverageShape struct {
	valid, aligned bool
	b              Rect
	r              float64
	bounds         Rect
	quads          [2][4]Point
	centers        [4]Point
}

func finiteShape(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func transformedShape(b Rect, r float64, tr ShapeTransform) coverageShape {
	if !finiteShape(b.X) || !finiteShape(b.Y) || !finiteShape(b.W) || !finiteShape(b.H) ||
		!finiteShape(r) || !finiteShape(tr.X) || !finiteShape(tr.Y) || !finiteShape(tr.Scale) ||
		!finiteShape(tr.Angle) || !finiteShape(tr.Center.X) || !finiteShape(tr.Center.Y) ||
		b.W <= 0 || b.H <= 0 || tr.Scale <= 0 {
		return coverageShape{}
	}
	r = max(0, min(r, b.W/2, b.H/2))
	sn, cs := math.Sincos(tr.Angle)
	mapPoint := func(x, y float64) Point {
		x, y = (x-tr.Center.X)*tr.Scale, (y-tr.Center.Y)*tr.Scale
		return Point{X: tr.Center.X + tr.X + x*cs - y*sn, Y: tr.Center.Y + tr.Y + x*sn + y*cs}
	}
	s := coverageShape{valid: true, r: r * tr.Scale, aligned: tr.Angle == 0}
	if s.aligned {
		o := mapPoint(b.X, b.Y)
		s.b = Rect{X: o.X, Y: o.Y, W: b.W * tr.Scale, H: b.H * tr.Scale}
		s.bounds = s.b
		return s
	}
	quad := func(x, y, w, h float64) [4]Point {
		return [4]Point{mapPoint(x, y), mapPoint(x+w, y), mapPoint(x+w, y+h), mapPoint(x, y+h)}
	}
	full := quad(b.X, b.Y, b.W, b.H)
	l, t, rr, bt := full[0].X, full[0].Y, full[0].X, full[0].Y
	for _, p := range full[1:] {
		l = min(l, p.X)
		t = min(t, p.Y)
		rr = max(rr, p.X)
		bt = max(bt, p.Y)
	}
	s.bounds = Rect{X: l, Y: t, W: rr - l, H: bt - t}
	// The union of two rectangles and four full corner disks equals the
	// rounded rectangle. The transformed union stays convex, hence a row
	// intersects a single interval even for circles and capsules.
	s.quads = [2][4]Point{quad(b.X+r, b.Y, b.W-2*r, b.H), quad(b.X, b.Y+r, b.W, b.H-2*r)}
	s.centers = [4]Point{mapPoint(b.X+r, b.Y+r), mapPoint(b.X+b.W-r, b.Y+r), mapPoint(b.X+b.W-r, b.Y+b.H-r), mapPoint(b.X+r, b.Y+b.H-r)}
	return s
}

func (s coverageShape) interval(y float64) (float64, float64, bool) {
	if !s.valid || y < s.bounds.Y || y >= s.bounds.Y+s.bounds.H {
		return 0, 0, false
	}
	if s.aligned {
		d := min(y-s.b.Y, s.b.Y+s.b.H-y)
		inset := 0.0
		if d < s.r {
			q := s.r - d
			inset = s.r - math.Sqrt(max(0, s.r*s.r-q*q))
		}
		l, r := s.b.X+inset, s.b.X+s.b.W-inset
		return l, r, r > l
	}
	left, right := math.Inf(1), math.Inf(-1)
	for _, q := range s.quads {
		for i, a := range q {
			b := q[(i+1)%4]
			if (a.Y <= y && y < b.Y) || (b.Y <= y && y < a.Y) {
				x := a.X + (b.X-a.X)*(y-a.Y)/(b.Y-a.Y)
				left = min(left, x)
				right = max(right, x)
			}
		}
	}
	if s.r > 0 {
		for _, c := range s.centers {
			dy := y - c.Y
			if math.Abs(dy) < s.r {
				dx := math.Sqrt(max(0, s.r*s.r-dy*dy))
				left = min(left, c.X-dx)
				right = max(right, c.X+dx)
			}
		}
	}
	return left, right, right > left
}

type coverageEvent struct {
	x            int
	outer, inner float64
}

// CoverageScratch owns reusable temporary storage for sparse shape
// integration. It is render-thread owned, not safe for concurrent use.
type CoverageScratch struct {
	events []coverageEvent
	last   map[coverageKey]int
}
type coverageKey struct {
	x0, x1       int
	outer, inner uint8
}

func (w *CoverageScratch) addRange(l, r int, v float64, inner bool) {
	if l >= r || v <= 0 {
		return
	}
	a, b := coverageEvent{x: l}, coverageEvent{x: r}
	if inner {
		a.inner = v
		b.inner = -v
	} else {
		a.outer = v
		b.outer = -v
	}
	w.events = append(w.events, a, b)
}

// Circle-sector antiderivative on the first quadrant. Integration of the
// horizontal disk interval is exact (up to floating-point roundoff).
func diskPrimitive(y, r float64) float64 {
	y = max(0, min(r, y))
	return .5 * (y*math.Sqrt(max(0, r*r-y*y)) + r*r*math.Asin(y/r))
}

func quarterDiskArea(x0, x1, y0, y1, r float64) float64 {
	if x1 <= x0 || y1 <= y0 || x0 >= r || y0 >= r {
		return 0
	}
	x1, y1 = min(r, x1), min(r, y1)
	if x1*x1+y1*y1 <= r*r {
		return (x1 - x0) * (y1 - y0)
	}
	if x0*x0+y0*y0 >= r*r {
		return 0
	}
	fullY := min(y1, math.Sqrt(max(0, r*r-x1*x1)))
	full := max(0, fullY-y0) * (x1 - x0)
	a, b := max(y0, fullY), min(y1, math.Sqrt(max(0, r*r-x0*x0)))
	if b <= a {
		return full
	}
	return max(0, full+diskPrimitive(b, r)-diskPrimitive(a, r)-x0*(b-a))
}

// Exact pixel intersection for the static/translated/scaled axis-aligned
// path. Clip the rectangle and remove just the portions of its corner
// quadrants outside the disk. No per-pixel supersampling is required here.
func (s coverageShape) pixelArea(x, y int) float64 {
	left, top, right, bottom := max(float64(x), s.b.X), max(float64(y), s.b.Y), min(float64(x+1), s.b.X+s.b.W), min(float64(y+1), s.b.Y+s.b.H)
	if left >= right || top >= bottom {
		return 0
	}
	area := (right - left) * (bottom - top)
	r := s.r
	if r <= 0 {
		return area
	}
	centers := [4][4]float64{
		{s.b.X + r, s.b.Y + r, -1, -1},
		{s.b.X + s.b.W - r, s.b.Y + r, 1, -1},
		{s.b.X + r, s.b.Y + s.b.H - r, -1, 1},
		{s.b.X + s.b.W - r, s.b.Y + s.b.H - r, 1, 1},
	}
	for _, c := range centers {
		x0, x1 := (left-c[0])*c[2], (right-c[0])*c[2]
		y0, y1 := (top-c[1])*c[3], (bottom-c[1])*c[3]
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		if y0 > y1 {
			y0, y1 = y1, y0
		}
		x0, x1 = max(0, x0), min(r, x1)
		y0, y1 = max(0, y0), min(r, y1)
		if x1 <= x0 || y1 <= y0 {
			continue
		}
		area -= (x1-x0)*(y1-y0) - quarterDiskArea(x0, x1, y0, y1, r)
	}
	return max(0, min(1, area))
}

func (w *CoverageScratch) alignedRow(s coverageShape, y int, clip image.Rectangle, inner bool) {
	top, bottom := max(float64(y), s.b.Y), min(float64(y+1), s.b.Y+s.b.H)
	if bottom <= top {
		return
	}
	// The central interval is covered throughout the row. Only its two
	// edge bands need exact disk integration, so work scales with perimeter.
	inset := func(y float64) float64 {
		d := min(y-s.b.Y, s.b.Y+s.b.H-y)
		if d >= s.r {
			return 0
		}
		q := s.r - d
		return s.r - math.Sqrt(max(0, s.r*s.r-q*q))
	}
	widest := inset(max(top, min(bottom, s.b.Y+s.b.H/2)))
	narrowest := max(inset(top), inset(bottom))
	l := max(clip.Min.X, int(math.Floor(s.b.X+widest)))
	r := min(clip.Max.X, int(math.Ceil(s.b.X+s.b.W-widest)))
	if r <= l {
		return
	}
	il := max(l, min(r, int(math.Ceil(s.b.X+narrowest))))
	ir := max(l, min(r, int(math.Floor(s.b.X+s.b.W-narrowest))))
	if il >= ir {
		for x := l; x < r; x++ {
			w.addRange(x, x+1, s.pixelArea(x, y), inner)
		}
		return
	}
	for x := l; x < il; x++ {
		w.addRange(x, x+1, s.pixelArea(x, y), inner)
	}
	w.addRange(il, ir, bottom-top, inner)
	for x := ir; x < r; x++ {
		w.addRange(x, x+1, s.pixelArea(x, y), inner)
	}
}

func (w *CoverageScratch) sampleRow(s coverageShape, y int, clip image.Rectangle, inner bool) {
	if !s.valid {
		return
	}
	if s.aligned {
		w.alignedRow(s, y, clip, inner)
		return
	}
	top, bottom := max(float64(y), s.bounds.Y), min(float64(y+1), s.bounds.Y+s.bounds.H)
	if bottom <= top {
		return
	}
	// The rotated path integrates its exact horizontal interval over
	// the subpixel row. Axis-aligned shapes use the analytic disk primitive.
	const n = 32
	weight := (bottom - top) / float64(n)
	for i := 0; i < n; i++ {
		l, r, ok := s.interval(top + (float64(i)+.5)*weight)
		if !ok {
			continue
		}
		l, r = max(l, float64(clip.Min.X)), min(r, float64(clip.Max.X))
		if r <= l {
			continue
		}
		lf, rf := int(math.Floor(l)), int(math.Floor(r))
		if lf == rf {
			w.addRange(lf, lf+1, (r-l)*weight, inner)
			continue
		}
		// Two fractional edge pixels and a range of entirely covered pixels.
		il, ir := int(math.Ceil(l)), int(math.Floor(r))
		w.addRange(lf, il, (float64(il)-l)*weight, inner)
		w.addRange(il, ir, weight, inner)
		w.addRange(ir, int(math.Ceil(r)), (r-float64(ir))*weight, inner)
	}
}

// RoundedCoverage emits a clipped, sparse area-coverage mesh for a solid
// rounded rectangle plus its optional inset. Pixel-aligned opaque interiors
// coalesce vertically; only edge coverage is sampled. The output reuses dst
// and never allocates a framebuffer or a mask proportional to shape area.
// A zero stroke width requests only the outer fill. The transform is applied
// before sampling, so fractional motion, uniform scale and rotation preserve
// the same device-space edge contract.
func (w *CoverageScratch) RoundedCoverage(dst []CoverageRect, b Rect, r, stroke float64, tr ShapeTransform, clip image.Rectangle) []CoverageRect {
	dst = dst[:0]
	if clip.Empty() || !finiteShape(stroke) || stroke < 0 {
		return dst
	}
	outer := transformedShape(b, r, tr)
	if !outer.valid {
		return dst
	}
	inner := coverageShape{}
	if stroke > 0 && b.W > 2*stroke && b.H > 2*stroke {
		inner = transformedShape(Rect{X: b.X + stroke, Y: b.Y + stroke, W: b.W - 2*stroke, H: b.H - 2*stroke}, max(0, min(r, b.W/2, b.H/2)-stroke), tr)
	}
	top, bottom := max(float64(clip.Min.Y), outer.bounds.Y), min(float64(clip.Max.Y), outer.bounds.Y+outer.bounds.H)
	if bottom <= top {
		return dst
	}
	y0, y1 := int(math.Floor(top)), int(math.Ceil(bottom))
	if w.last == nil {
		w.last = make(map[coverageKey]int)
	} else {
		clear(w.last)
	}
	for y := y0; y < y1; y++ {
		w.events = w.events[:0]
		w.sampleRow(outer, y, clip, false)
		w.sampleRow(inner, y, clip, true)
		if len(w.events) == 0 {
			continue
		}
		slices.SortFunc(w.events, func(a, b coverageEvent) int {
			if a.x < b.x {
				return -1
			}
			if a.x > b.x {
				return 1
			}
			return 0
		})
		var o, in float64
		var pending coverageKey
		hasPending := false
		flush := func() {
			if !hasPending {
				return
			}
			if i, ok := w.last[pending]; ok && dst[i].Rect.Max.Y == y {
				dst[i].Rect.Max.Y++
			} else {
				w.last[pending] = len(dst)
				dst = append(dst, CoverageRect{Rect: image.Rect(pending.x0, y, pending.x1, y+1), Outer: pending.outer, Inner: pending.inner})
			}
			hasPending = false
		}
		for i := 0; i < len(w.events); {
			x := w.events[i].x
			for i < len(w.events) && w.events[i].x == x {
				o += w.events[i].outer
				in += w.events[i].inner
				i++
			}
			if i >= len(w.events) {
				break
			}
			next := w.events[i].x
			oc := coverage(o)
			ic := min(oc, coverage(in))
			if next <= x || oc == 0 {
				flush()
				continue
			}
			if hasPending && pending.x1 == x && pending.outer == oc && pending.inner == ic {
				pending.x1 = next
				continue
			}
			flush()
			pending = coverageKey{x0: x, x1: next, outer: oc, inner: ic}
			hasPending = true
		}
		flush()
	}
	return dst
}
