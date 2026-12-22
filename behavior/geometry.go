// Package behavior contains native-renderer-independent interaction state machines.
// Mutable controllers are owned by the application/UI thread, never shared across
// the renderer mailbox. Time and input are provided by the caller for deterministic tests.
package behavior

import "math"

// Point locates a position in two dimensions.
type Point struct{ X, Y float64 }

// Rect describes an axis-aligned box by its origin and size.
type Rect struct{ X, Y, W, H float64 }

// Contains reports whether the point lies within the rectangle.
func (r Rect) Contains(p Point) bool {
	return p.X >= r.X && p.X <= r.X+r.W && p.Y >= r.Y && p.Y <= r.Y+r.H
}

// Intersects reports whether two rectangles overlap.
func (r Rect) Intersects(s Rect) bool {
	return r.X < s.X+s.W && s.X < r.X+r.W && r.Y < s.Y+s.H && s.Y < r.Y+r.H
}

// Center returns the midpoint of the rectangle.
func (r Rect) Center() Point { return Point{r.X + r.W/2, r.Y + r.H/2} }

// Clamp limits a value to the supplied interval.
func Clamp(v, lo, hi float64) float64 {
	if hi < lo {
		hi = lo
	}
	return math.Max(lo, math.Min(hi, v))
}

// NormalizeRect constructs a rectangle from corners in either drag direction.
func NormalizeRect(a, b Point) Rect {
	return Rect{math.Min(a.X, b.X), math.Min(a.Y, b.Y), math.Abs(a.X - b.X), math.Abs(a.Y - b.Y)}
}
