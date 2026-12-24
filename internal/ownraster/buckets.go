package ownraster

import (
	"cmp"
	"image"
	"math"
	"slices"
)

type bucketEdge struct {
	edge     Edge
	from, to int
	wind     int32
}
type sampleCross struct{ x, wind int32 }

// sampleBoundary finds the first sample center >= y. The arithmetic estimate
// is normally exact, but a large negative clip origin can erase a one-ULP
// difference near a sample center. Recheck against the original predicate.
func sampleBoundary(y, minY float64, n int) int {
	if y <= minY+.0625 {
		return 0
	}
	if y > minY+(float64(n)-.5)/8 {
		return n
	}
	i := max(0, min(n, int(math.Ceil((y-minY)*8-.5))))
	for i > 0 && minY+(float64(i)-.5)/8 >= y {
		i--
	}
	for i < n && minY+(float64(i)+.5)/8 < y {
		i++
	}
	return i
}

// CompileBuckets traverses each directed edge once, scatters its intersections
// into contiguous subscanline buckets, then reconstructs exact coverage events.
// Quantized crossing order is sufficient: crossings sharing a sample boundary
// cannot contain a horizontal sample between them. No quantization of vertices.
func (w *CoverageWorkspace) CompileBuckets(p *Path, bounds image.Rectangle, rule FillRule, out *StripMask) {
	w.compileBucketsMode(p, bounds, rule, out, Scalar)
}

func (w *CoverageWorkspace) compileBucketsMode(p *Path, bounds image.Rectangle, rule FillRule, out *StripMask, mode SIMDMode) {
	p.Close()
	out.Bounds = bounds
	out.Strips = out.Strips[:0]
	out.Alpha = out.Alpha[:0]
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return
	}
	if width > math.MaxInt32/8 || height > math.MaxInt32/8 {
		panic("unsupported bucket dimensions")
	}
	if cap(w.eventDelta) < width+1 {
		w.eventDelta = make([]int16, width+1)
	} else {
		w.eventDelta = w.eventDelta[:width+1]
	}
	words := (width + 64) / 64
	if cap(w.eventBits) < words {
		w.eventBits = make([]uint64, words)
	} else {
		w.eventBits = w.eventBits[:words]
	}
	n := height * 8
	w.bucketCounts = growInt(w.bucketCounts, n+1)
	w.bucketStarts = growInt(w.bucketStarts, n+1)
	w.bucketCursor = growInt(w.bucketCursor, n)
	clear(w.bucketCounts)
	w.bucketRanges = w.bucketRanges[:0]
	minY, minX := float64(bounds.Min.Y), float64(bounds.Min.X)
	for _, e := range p.edges {
		if e.A.Y == e.B.Y {
			continue
		}
		lo, hi := min(e.A.Y, e.B.Y), max(e.A.Y, e.B.Y)
		from := sampleBoundary(lo, minY, n)
		to := sampleBoundary(hi, minY, n)
		if from >= to {
			continue
		}
		wind := int32(1)
		if e.B.Y < e.A.Y {
			wind = -1
		}
		w.bucketRanges = append(w.bucketRanges, bucketEdge{e, from, to, wind})
		w.bucketCounts[from]++
		w.bucketCounts[to]--
	}
	// Prefix sum counts the precise number of intersections in every bucket.
	total, active := 0, 0
	for i := 0; i < n; i++ {
		active += w.bucketCounts[i]
		w.bucketStarts[i] = total
		w.bucketCursor[i] = total
		total += active
	}
	w.bucketStarts[n] = total
	if cap(w.bucketCrosses) < total {
		w.bucketCrosses = make([]sampleCross, total)
	} else {
		w.bucketCrosses = w.bucketCrosses[:total]
	}
	if mode != Scalar && supportsSIMD(mode) {
		if cap(w.bucketQuant) < n {
			w.bucketQuant = make([]int32, n)
		} else {
			w.bucketQuant = w.bucketQuant[:n]
		}
	} else {
		mode = Scalar
	}
	for _, r := range w.bucketRanges {
		e := r.edge
		dx, dy := e.B.X-e.A.X, e.B.Y-e.A.Y
		i := r.from
		if mode != Scalar && r.to-i >= 8 {
			// SIMD evaluates exactly the same IEEE operations in parallel.
			count := quantizeSIMD(w.bucketQuant[:r.to-i], i, e, minX, minY, width, mode)
			for k := 0; k < count; k++ {
				j := w.bucketCursor[i+k]
				w.bucketCrosses[j] = sampleCross{w.bucketQuant[k], r.wind}
				w.bucketCursor[i+k] = j + 1
			}
			i += count
		}
		for ; i < r.to; i++ {
			yy := minY + (float64(i)+.5)/8
			x := e.A.X + (yy-e.A.Y)/dy*dx
			q := int32(max(0, min(width*8, int(math.Ceil((x-minX)*8-.5)))))
			j := w.bucketCursor[i]
			w.bucketCrosses[j] = sampleCross{q, r.wind}
			w.bucketCursor[i] = j + 1
		}
	}
	for y := 0; y < height; y++ {
		xmin, xmax := width, 0
		for sy := 0; sy < 8; sy++ {
			i := y*8 + sy
			hits := w.bucketCrosses[w.bucketStarts[i]:w.bucketStarts[i+1]]
			// In a simple row there are exactly two boundaries; their
			// interval is filled for both rules, regardless of orientation.
			if len(hits) == 2 {
				l, r := int(min(hits[0].x, hits[1].x)), int(max(hits[0].x, hits[1].x))
				if l < r {
					xmin = min(xmin, l/8)
					xmax = max(xmax, (r-1)/8+1)
					w.addInterval(l, r)
				}
				continue
			}
			if len(hits) < 24 {
				for j := 1; j < len(hits); j++ {
					v := hits[j]
					k := j
					for k > 0 && hits[k-1].x > v.x {
						hits[k] = hits[k-1]
						k--
					}
					hits[k] = v
				}
			} else {
				slices.SortFunc(hits, func(a, b sampleCross) int { return cmp.Compare(a.x, b.x) })
			}
			winding, prev := int32(0), 0
			for _, hit := range hits {
				inside := winding != 0
				if rule == EvenOdd {
					inside = winding%2 != 0
				}
				r := int(hit.x)
				if inside && prev < r {
					xmin = min(xmin, prev/8)
					xmax = max(xmax, (r-1)/8+1)
					w.addInterval(prev, r)
				}
				winding += hit.wind
				prev = r
			}
		}
		if xmin < xmax {
			w.emitEvents(y, xmin, xmax, out)
		}
	}
}
