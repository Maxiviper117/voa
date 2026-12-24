package ownraster

import (
	"cmp"
	"image"
	"math"
	"math/bits"
	"slices"
)

// CompileEvents preserves the exact 8x8 reference samples but records only
// places where cumulative coverage changes. Interior runs are emitted without
// scanning or clearing their pixels. The terminal event at width is valid.
func (w *CoverageWorkspace) CompileEvents(p *Path, bounds image.Rectangle, rule FillRule, out *StripMask) {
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
						w.addInterval(l, r)

					}
				}
				winding += hit.wind
				prev = hit.x
			}
		}
		if xmin < xmax {
			w.emitEvents(y, xmin, xmax, out)
		}
	}
}

// addDelta marks an event even if it cancels another event at the same x;
// the emitter clears each touched slot before the scratch is reused.
func (w *CoverageWorkspace) addDelta(x, d int) {
	if d == 0 {
		return
	}
	w.eventDelta[x] += int16(d)
	w.eventBits[x>>6] |= uint64(1) << uint(x&63)
}

// One horizontal subscan interval contributes up to eight samples to each
// pixel. Encode the partial endpoints and constant interior as <=4 events.
func (w *CoverageWorkspace) addInterval(l, r int) {
	first, last := l/8, (r-1)/8
	if first == last {
		w.addDelta(first, r-l)
		w.addDelta(first+1, l-r)
		return
	}
	left, right := 8-l%8, (r-1)%8+1
	w.addDelta(first, left)
	if first+1 == last {
		w.addDelta(last, right-left)
	} else {
		w.addDelta(first+1, 8-left)
		w.addDelta(last, right-8)
	}
	w.addDelta(last+1, -right)
}

// emitEventRun merges adjacent runs of the same coverage *kind*, keeping
// variable alpha contiguous, and emits opaque interior with no alpha bytes.
func emitEventRun(out *StripMask, y, lo, hi, coverage int) {
	if hi <= lo || coverage == 0 {
		return
	}
	offset := int32(-1)
	if coverage != 64 {
		offset = int32(len(out.Alpha))
		alpha := uint8((coverage*255 + 32) / 64)
		for x := lo; x < hi; x++ {
			out.Alpha = append(out.Alpha, alpha)
		}
	}
	if n := len(out.Strips); n > 0 {
		prev := &out.Strips[n-1]
		if int(prev.Y) == y && int(prev.X+prev.Length) == lo && (prev.Offset >= 0) == (offset >= 0) {
			prev.Length += int32(hi - lo)
			return
		}
	}
	out.Strips = append(out.Strips, Strip{int32(y), int32(lo), int32(hi - lo), offset})
}

func (w *CoverageWorkspace) emitEvents(y, xmin, xmax int, out *StripMask) {
	run, prev := 0, xmin
	for word := xmin >> 6; word <= xmax>>6; word++ {
		pending := w.eventBits[word]
		w.eventBits[word] = 0
		for pending != 0 {
			bit := bits.TrailingZeros64(pending)
			x := word*64 + bit
			d := int(w.eventDelta[x])
			w.eventDelta[x] = 0
			pending &= pending - 1
			if d == 0 {
				continue
			}
			emitEventRun(out, y, prev, x, run)
			run += d
			prev = x
		}
	}
}
