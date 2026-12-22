// Package behavior contains native-renderer-independent interaction state machines.
// Mutable controllers are owned by the application/UI thread, never shared across
// the renderer mailbox. Time and input are provided by the caller for deterministic tests.
package behavior

import "math"

type Point struct{ X, Y float64 }
type Rect struct{ X, Y, W, H float64 }

func (r Rect) Contains(p Point) bool {
	return p.X >= r.X && p.X <= r.X+r.W && p.Y >= r.Y && p.Y <= r.Y+r.H
}
func (r Rect) Intersects(s Rect) bool {
	return r.X < s.X+s.W && s.X < r.X+r.W && r.Y < s.Y+s.H && s.Y < r.Y+r.H
}
func (r Rect) Center() Point { return Point{r.X + r.W/2, r.Y + r.H/2} }
func Clamp(v, lo, hi float64) float64 {
	if hi < lo {
		hi = lo
	}
	return math.Max(lo, math.Min(hi, v))
}
func NormalizeRect(a, b Point) Rect {
	return Rect{math.Min(a.X, b.X), math.Min(a.Y, b.Y), math.Abs(a.X - b.X), math.Abs(a.Y - b.Y)}
}
