package ownraster

import (
	"cmp"
	"image"
	"math"
	"slices"
	"sort"
)

// Strip denotes a horizontal covered run. Offset is -1 for full coverage;
// otherwise it indexes only the partial-coverage samples in StripMask.Alpha.
type Strip struct{ Y, X, Length, Offset int32 }

// StripMask stores interior spans implicitly and edge samples explicitly.
// Coordinates in strips are local to Bounds. Scratch and result storage can be reused.
type StripMask struct {
	Bounds image.Rectangle
	Strips []Strip
	Alpha  []uint8
}

// StorageBytes measures used compact payload, excluding slice capacities and headers.
func (m *StripMask) StorageBytes() int { return len(m.Strips)*16 + len(m.Alpha) }

// CoverageImage expands the compact representation for correctness tests.
func (m *StripMask) CoverageImage() []uint8 {
	w, h := m.Bounds.Dx(), m.Bounds.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	a := make([]uint8, w*h)
	for _, r := range m.Strips {
		start := int(r.Y)*w + int(r.X)
		dst := a[start : start+int(r.Length)]
		if r.Offset < 0 {
			for i := range dst {
				dst[i] = 255
			}
		} else {
			copy(dst, m.Alpha[int(r.Offset):int(r.Offset+r.Length)])
		}
	}
	return a
}

type stripEdge struct {
	edge   Edge
	lo, hi float64
	wind   int
}
type stripCross struct {
	x    float64
	wind int
}

// CoverageWorkspace owns active-edge tables and row scratch for one worker.
// An output StripMask is independent of the workspace and safe to retain.
type CoverageWorkspace struct {
	bucketQuant                              []int32
	edges                                    []stripEdge
	active                                   []stripEdge
	hits                                     []stripCross
	counts, diff                             []int
	eventDelta                               []int16
	eventBits                                []uint64
	bucketRanges                             []bucketEdge
	bucketCounts, bucketStarts, bucketCursor []int
	bucketCrosses                            []sampleCross
}

func growInt(v []int, n int) []int {
	if cap(v) < n {
		return make([]int, n)
	}
	return v[:n]
}

// Compile generates boundary-only antialias coverage and opaque interior runs.
// The reference sampling grid and winding rules are identical to PathMask.
// Edges are activated only over intersecting subscanlines; the intersection
// expression intentionally matches the reference rather than accumulating FP drift.
func (w *CoverageWorkspace) Compile(p *Path, bounds image.Rectangle, rule FillRule, out *StripMask) {
	p.Close()
	out.Bounds = bounds
	out.Strips = out.Strips[:0]
	out.Alpha = out.Alpha[:0]
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return
	}
	if width > math.MaxInt32/8 || height > math.MaxInt32 {
		panic("unsupported strip dimensions")
	}
	w.counts = growInt(w.counts, width)
	w.diff = growInt(w.diff, width+1)
	w.edges = w.edges[:0]
	w.active = w.active[:0]
	for _, e := range p.edges {
		if e.A.Y == e.B.Y {
			continue
		}
		lo, hi := min(e.A.Y, e.B.Y), max(e.A.Y, e.B.Y)
		if hi <= float64(bounds.Min.Y) || lo >= float64(bounds.Max.Y) {
			continue
		}
		wind := 1
		if e.B.Y < e.A.Y {
			wind = -1
		}
		w.edges = append(w.edges, stripEdge{e, lo, hi, wind})
	}
	slices.SortFunc(w.edges, func(a, b stripEdge) int { return cmp.Compare(a.lo, b.lo) })
	edgeIndex := 0
	for y := 0; y < height; y++ {
		clear(w.counts)
		clear(w.diff)
		xmin, xmax := width, 0
		for sy := 0; sy < subpixels; sy++ {
			yy := float64(bounds.Min.Y+y) + (float64(sy)+.5)/subpixels
			// Compact active edges in place. No per-scanline allocation.
			active := w.active[:0]
			for _, e := range w.active {
				if yy < e.hi {
					active = append(active, e)
				}
			}
			for edgeIndex < len(w.edges) && w.edges[edgeIndex].lo <= yy {
				e := w.edges[edgeIndex]
				edgeIndex++
				if yy < e.hi {
					active = append(active, e)
				}
			}
			w.active = active
			w.hits = w.hits[:0]
			for _, e := range active {
				d := (yy - e.edge.A.Y) / (e.edge.B.Y - e.edge.A.Y) * (e.edge.B.X - e.edge.A.X)
				w.hits = append(w.hits, stripCross{e.edge.A.X + d, e.wind})
			}
			// Common small active sets benefit from typed, allocation-free insertion sort.
			if len(w.hits) < 24 {
				for j := 1; j < len(w.hits); j++ {
					v := w.hits[j]
					k := j
					for k > 0 && w.hits[k-1].x > v.x {
						w.hits[k] = w.hits[k-1]
						k--
					}
					w.hits[k] = v
				}
			} else {
				slices.SortFunc(w.hits, func(a, b stripCross) int { return cmp.Compare(a.x, b.x) })
			}
			winding := 0
			prev := 0.
			for _, hit := range w.hits {
				inside := winding != 0
				if rule == EvenOdd {
					inside = winding%2 != 0
				}
				if inside && hit.x > prev {
					l := max(0, min(width*subpixels, int(math.Ceil((prev-float64(bounds.Min.X))*subpixels-.5))))
					r := max(0, min(width*subpixels, int(math.Ceil((hit.x-float64(bounds.Min.X))*subpixels-.5))))
					if l < r {
						first, last := l/subpixels, (r-1)/subpixels
						xmin = min(xmin, first)
						xmax = max(xmax, last+1)
						if first == last {
							w.counts[first] += r - l
						} else {
							w.counts[first] += subpixels - l%subpixels
							w.counts[last] += (r-1)%subpixels + 1
							if first+1 < last {
								w.diff[first+1] += subpixels
								w.diff[last] -= subpixels
							}
						}
					}
				}
				winding += hit.wind
				prev = hit.x
			}
		}
		if xmin >= xmax {
			continue
		}
		run := 0
		start, kind, offset := -1, 0, -1
		for x := xmin; x < xmax; x++ {
			run += w.diff[x]
			c := w.counts[x] + run
			nextKind := 0
			if c == 64 {
				nextKind = 1
			} else if c > 0 {
				nextKind = 2
			}
			if nextKind != kind {
				if kind != 0 {
					out.Strips = append(out.Strips, Strip{int32(y), int32(start), int32(x - start), int32(offset)})
				}
				kind = nextKind
				start = x
				offset = -1
				if kind == 2 {
					offset = len(out.Alpha)
				}
			}
			if kind == 2 {
				out.Alpha = append(out.Alpha, uint8((c*255+32)/64))
			}
		}
		if kind != 0 {
			out.Strips = append(out.Strips, Strip{int32(y), int32(start), int32(xmax - start), int32(offset)})
		}
	}
}

// PaintStrips draws compact coverage at the given device origin, clipped to both
// the supplied rectangle and target. Painter order is preserved by the caller.
// The destination must be opaque; opacity is the source alpha multiplied by
// edge coverage with the same exact integer rounding in all modes.
func (s *Surface) PaintStrips(x, y int, m *StripMask, color uint32, opacity uint8, clip image.Rectangle, mode SIMDMode) {
	if m == nil || opacity == 0 {
		return
	}
	clip = clip.Intersect(image.Rect(0, 0, s.W, s.H))
	first := 0
	if clip.Min.Y > y {
		first = sort.Search(len(m.Strips), func(i int) bool { return y+int(m.Strips[i].Y) >= clip.Min.Y })
	}
	for _, r := range m.Strips[first:] {
		yy := y + int(r.Y)
		if yy >= clip.Max.Y {
			break
		}
		if yy < clip.Min.Y {
			continue
		}
		sx := x + int(r.X)
		lo, hi := max(sx, clip.Min.X), min(sx+int(r.Length), clip.Max.X)
		if lo >= hi {
			continue
		}
		dst := s.Pixels[yy*s.W+lo : yy*s.W+hi]
		if r.Offset < 0 {
			BlendUniform(dst, color, opacity, mode)
		} else {
			offset := int(r.Offset) + lo - sx
			BlendCoverage(dst, m.Alpha[offset:offset+hi-lo], color, opacity, mode)
		}
	}
}
