package ownraster

import (
	"image"
	"math"
	"sort"
)

// Point is a device-space coordinate.
type Point struct{ X, Y float64 }

// Edge is a flattened directed line segment.
type Edge struct{ A, B Point }

// FillRule defines which winding counts are filled.
type FillRule uint8

// NonZero and EvenOdd are the supported winding rules.
const (
	NonZero FillRule = iota
	EvenOdd
)

// Path accumulates closed contours as adaptive flattened segments.
type Path struct {
	edges          []Edge
	current, start Point
	open           bool
}

// MoveTo closes any previous contour and starts another.
func (p *Path) MoveTo(x, y float64) {
	p.Close()
	p.current = Point{x, y}
	p.start = p.current
	p.open = true
}

// LineTo appends a directed line to the contour.
func (p *Path) LineTo(x, y float64) {
	if !p.open {
		p.MoveTo(x, y)
		return
	}
	q := Point{x, y}
	if q != p.current {
		p.edges = append(p.edges, Edge{p.current, q})
	}
	p.current = q
}

// Close closes the active contour.
func (p *Path) Close() {
	if p.open {
		p.LineTo(p.start.X, p.start.Y)
		p.open = false
	}
}
func middle(a, b Point) Point { return Point{(a.X + b.X) * .5, (a.Y + b.Y) * .5} }
func flat(a, b, c Point) bool {
	dx, dy := c.X-a.X, c.Y-a.Y
	d := dx*dx + dy*dy
	if d == 0 {
		return math.Hypot(b.X-a.X, b.Y-a.Y) <= .0625
	}
	// use distance to chord, including projection so collinear reversing curves
	// are not collapsed into an incorrect single line.
	q := (b.X-a.X)*dx + (b.Y-a.Y)*dy
	if q < 0 || q > d {
		return false
	}
	cross := (b.X-a.X)*dy - (b.Y-a.Y)*dx
	return cross*cross <= d*(.0625*.0625)
}

// QuadTo flattens a quadratic curve to subpixel precision.
func (p *Path) QuadTo(cx, cy, x, y float64) {
	a, b, c := p.current, Point{cx, cy}, Point{x, y}
	var emit func(Point, Point, Point, int)
	emit = func(a, b, c Point, depth int) {
		if depth >= 16 || flat(a, b, c) {
			p.LineTo(c.X, c.Y)
			return
		}
		ab, bc := middle(a, b), middle(b, c)
		m := middle(ab, bc)
		emit(a, ab, m, depth+1)
		emit(m, bc, c, depth+1)
	}
	emit(a, b, c, 0)
}

// CubicTo flattens a cubic curve to subpixel precision.
func (p *Path) CubicTo(cx, cy, dx, dy, x, y float64) {
	a, b, c, d := p.current, Point{cx, cy}, Point{dx, dy}, Point{x, y}
	var emit func(Point, Point, Point, Point, int)
	emit = func(a, b, c, d Point, depth int) {
		if depth >= 16 || (flat(a, b, d) && flat(a, c, d)) {
			p.LineTo(d.X, d.Y)
			return
		}
		ab, bc, cd := middle(a, b), middle(b, c), middle(c, d)
		abc, bcd := middle(ab, bc), middle(bc, cd)
		m := middle(abc, bcd)
		emit(a, ab, abc, m, depth+1)
		emit(m, bcd, cd, d, depth+1)
	}
	emit(a, b, c, d, 0)
}

type crossing struct {
	x float64
	w int
}

const subpixels = 8

// PathMask clips allocation to bounds. Winding spans add partial endpoints;
// fully covered interiors are accumulated via a difference array, avoiding
// the 64-per-pixel point-in-polygon loop used by the independent test oracle.
func (p *Path) PathMask(bounds image.Rectangle, rule FillRule) *Mask {
	p.Close()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return NewMask(0, 0, nil)
	}
	a := make([]uint8, w*h)
	counts := make([]int, w)
	diff := make([]int, w+1)
	hits := make([]crossing, 0, len(p.edges))
	for y := 0; y < h; y++ {
		clear(counts)
		clear(diff)
		for sy := 0; sy < subpixels; sy++ {
			yy := float64(bounds.Min.Y+y) + (float64(sy)+.5)/subpixels
			hits = hits[:0]
			for _, e := range p.edges {
				if e.A.Y == e.B.Y {
					continue
				}
				lo, hi := min(e.A.Y, e.B.Y), max(e.A.Y, e.B.Y)
				if yy < lo || yy >= hi {
					continue
				}
				dx := (yy - e.A.Y) / (e.B.Y - e.A.Y) * (e.B.X - e.A.X)
				wind := 1
				if e.B.Y < e.A.Y {
					wind = -1
				}
				hits = append(hits, crossing{e.A.X + dx, wind})
			}
			sort.Slice(hits, func(i, j int) bool { return hits[i].x < hits[j].x })
			winding := 0
			prev := 0.
			for _, hit := range hits {
				inside := winding != 0
				if rule == EvenOdd {
					inside = winding%2 != 0
				}
				if inside && hit.x > prev {
					l := max(0, min(w*subpixels, int(math.Ceil((prev-float64(bounds.Min.X))*subpixels-.5))))
					r := max(0, min(w*subpixels, int(math.Ceil((hit.x-float64(bounds.Min.X))*subpixels-.5))))
					if l < r {
						first, last := l/subpixels, (r-1)/subpixels
						if first == last {
							counts[first] += r - l
						} else {
							counts[first] += subpixels - l%subpixels
							counts[last] += (r-1)%subpixels + 1
							if first+1 < last {
								diff[first+1] += subpixels
								diff[last] -= subpixels
							}
						}
					}
				}
				winding += hit.w
				prev = hit.x
			}
		}
		run := 0
		for x := 0; x < w; x++ {
			run += diff[x]
			a[y*w+x] = uint8(((counts[x]+run)*255 + 32) / 64)
		}
	}
	return NewMask(w, h, a)
}
