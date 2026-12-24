package ownraster

import "image"

func layerRow(b *layerBitmap, y int) ([]uint32, []layerRun) {
	if y < 0 || y >= b.bounds.Dy() {
		return nil, nil
	}
	w := b.bounds.Dx()
	return b.pix[y*w : (y+1)*w], b.runs[b.rows[y]:b.rows[y+1]]
}

func layerRowSample(row []uint32, x int) uint32 {
	if uint(x) >= uint(len(row)) {
		return 0
	}
	return row[x]
}

// Scale two premultiplied pixels by complementary 8-bit interpolation weights.
// Exact round-to-nearest at denominator 256; no division or layer repaint.
func lerpLayer(a, b uint32, weight uint8) uint32 {
	w := uint32(weight)
	inv := 256 - w
	const lanes = uint32(0x00ff00ff)
	rb := (a&lanes)*inv + (b&lanes)*w + 0x00800080
	ag := ((a>>8)&lanes)*inv + ((b>>8)&lanes)*w + 0x00800080
	return ((rb >> 8) & lanes) | (((ag >> 8) & lanes) << 8)
}

func layerWideLanes(c uint32) uint64 {
	return uint64(c&255) | uint64(c&0x00ff0000)<<16
}

// Four tap bilinear interpolation, exact at denominator 65536. The wide
// packed lanes preserve full precision until the final single rounding.
func bilerpLayer(a, b, c, d uint32, w0, w1, w2, w3 uint64) uint32 {
	rb := layerWideLanes(a)*w0 + layerWideLanes(b)*w1 + layerWideLanes(c)*w2 + layerWideLanes(d)*w3
	ag := layerWideLanes(a>>8)*w0 + layerWideLanes(b>>8)*w1 + layerWideLanes(c>>8)*w2 + layerWideLanes(d>>8)*w3
	const half = uint64(0x0000800000008000)
	const lanes = uint64(0x000000ff000000ff)
	rb = ((rb + half) >> 16) & lanes
	ag = ((ag + half) >> 16) & lanes
	return uint32(rb) | uint32(rb>>32)<<16 | uint32(ag)<<8 | uint32(ag>>32)<<24
}

// Filter only the union of active source spans, expanded by the fractional
// offset. This avoids visiting large transparent areas in sparse cached images.
func blitLayerFractional(dst, src *layerBitmap, at image.Point, fx, fy, opacity uint8, clip image.Rectangle, mode SIMDMode, stats *LayerFrameStats) {
	bounds := src.bounds.Add(at)
	expandX := 0
	if fx != 0 {
		expandX = 1
		bounds.Max.X++
	}
	if fy != 0 {
		bounds.Max.Y++
	}
	show := bounds.Intersect(clip).Intersect(dst.bounds)
	if show.Empty() {
		return
	}
	dw := dst.bounds.Dx()
	fx64, fy64 := uint64(fx), uint64(fy)
	w0, w1 := (256-fx64)*(256-fy64), fx64*(256-fy64)
	w2, w3 := (256-fx64)*fy64, fx64*fy64
	left, right := show.Min.X-at.X-src.bounds.Min.X, show.Max.X-at.X-src.bounds.Min.X
	for y := show.Min.Y; y < show.Max.Y; y++ {
		sy := y - at.Y - src.bounds.Min.Y
		row, runs := layerRow(src, sy)
		var prevRow []uint32
		var prevRuns []layerRun
		if fy != 0 {
			prevRow, prevRuns = layerRow(src, sy-1)
		}
		emit := func(l, h int) {
			l, h = max(left, l), min(right, h)
			if h <= l {
				return
			}
			start := (y-dst.bounds.Min.Y)*dw + l + at.X + src.bounds.Min.X - dst.bounds.Min.X
			drow := dst.pix[start : start+h-l]
			stats.ResampledPixels += int64(len(drow))
			stats.CompositePixels += int64(len(drow))
			filterLayerSpan(drow, row, prevRow, l, fx, fy, opacity, mode, w0, w1, w2, w3)

		}
		// Merge both sorted run streams into disjoint intervals. Adjacent
		// opaque/partial run boundaries must not be filtered twice.
		currLo, currHi := -1, -1
		for len(runs) > 0 || len(prevRuns) > 0 {
			var run layerRun
			if len(prevRuns) == 0 || (len(runs) > 0 && runs[0].start <= prevRuns[0].start) {
				run, runs = runs[0], runs[1:]
			} else {
				run, prevRuns = prevRuns[0], prevRuns[1:]
			}
			if currHi < run.start {
				emit(currLo, currHi)
				currLo, currHi = run.start, run.end+expandX
			} else if run.end+expandX > currHi {
				currHi = run.end + expandX
			}
		}
		emit(currLo, currHi)
	}
}

// filterLayerSpan vectorizes only the contiguous interior where every required
// source tap is addressable. Clipped and transparent boundary taps use scalar
// sampling, including the first/last padded row or column.
func filterLayerSpan(dst, row, prev []uint32, x int, fx, fy, opacity uint8, mode SIMDMode, w0, w1, w2, w3 uint64) {
	if mode != Scalar && len(dst) >= 16 {
		lo, hi := max(0, -x), min(len(dst), len(row)-x)
		if fx != 0 {
			lo = max(lo, 1-x)
		}
		if fy != 0 {
			hi = min(hi, len(prev)-x)
		}
		if hi-lo >= 16 {
			filterLayerScalar(dst[:lo], row, prev, x, fx, fy, opacity, w0, w1, w2, w3)
			n := filterLayerSIMD(dst[lo:hi], row, prev, x+lo, fx, fy, opacity, mode)
			filterLayerScalar(dst[lo+n:], row, prev, x+lo+n, fx, fy, opacity, w0, w1, w2, w3)
			return
		}
	}
	filterLayerScalar(dst, row, prev, x, fx, fy, opacity, w0, w1, w2, w3)
}

func filterLayerScalar(dst, row, prev []uint32, x int, fx, fy, opacity uint8, w0, w1, w2, w3 uint64) {
	switch {
	case fy == 0:
		last := layerRowSample(row, x-1)
		for i := range dst {
			c := layerRowSample(row, x+i)
			s := lerpLayer(c, last, fx)
			last = c
			if opacity != 255 {
				s = scaleLayerPixel(s, opacity)
			}
			dst[i] = layerOver(dst[i], s)
		}
	case fx == 0:
		for i := range dst {
			s := lerpLayer(layerRowSample(row, x+i), layerRowSample(prev, x+i), fy)
			if opacity != 255 {
				s = scaleLayerPixel(s, opacity)
			}
			dst[i] = layerOver(dst[i], s)
		}
	default:
		last, prevLast := layerRowSample(row, x-1), layerRowSample(prev, x-1)
		for i := range dst {
			c, p := layerRowSample(row, x+i), layerRowSample(prev, x+i)
			s := bilerpLayer(c, last, p, prevLast, w0, w1, w2, w3)
			last, prevLast = c, p
			if opacity != 255 {
				s = scaleLayerPixel(s, opacity)
			}
			dst[i] = layerOver(dst[i], s)
		}
	}
}
