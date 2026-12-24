package ownraster

import "image"

// renderLayerShadow uses an exact separable box filter with a fixed denominator
// and zero padding outside the alpha source. The horizontal sums retain full
// precision until the final pass; cost is proportional to pixels, not radius².
// Body content is then painted over the colored shadow, preserving group alpha.
func (l *Layer) renderLayerShadow(mode SIMDMode, stats *LayerFrameStats) {
	s, body := l.shadow, &l.body
	r := s.Radius
	sw, sh := body.bounds.Dx(), body.bounds.Dy()
	tw, th := sw+2*r, sh+2*r
	shadow := shadowBounds(body.bounds, s)
	l.effect.reset(body.bounds.Union(shadow))

	// For padded x, center lies at x-radius in the source. The inclusive
	// window [x-2r,x] has only transparent padding beyond source edges.
	horizontal := resizeLayers(l.blurRows, tw*sh)
	l.blurRows = horizontal
	for y := 0; y < sh; y++ {
		src := body.pix[y*sw : (y+1)*sw]
		out := horizontal[y*tw : (y+1)*tw]
		var sum uint32
		for x := 0; x < tw; x++ {
			if x < sw {
				sum += src[x] >> 24
			}
			if remove := x - 2*r - 1; remove >= 0 && remove < sw {
				sum -= src[remove] >> 24
			}
			out[x] = sum
		}
	}

	// Row-major vertical pass uses running column sums. Division occurs once
	// after both passes, matching the direct two-dimensional filter exactly.
	columns := resizeLayers(l.blurSums, tw)
	l.blurSums = columns
	clear(columns)
	denom := uint32((2*r + 1) * (2*r + 1))
	ew := l.effect.bounds.Dx()
	for y := 0; y < th; y++ {
		if y < sh {
			row := horizontal[y*tw : (y+1)*tw]
			for x, n := range row {
				columns[x] += n
			}
		}
		if remove := y - 2*r - 1; remove >= 0 && remove < sh {
			row := horizontal[remove*tw : (remove+1)*tw]
			for x, n := range row {
				columns[x] -= n
			}
		}
		start := (shadow.Min.Y+y-l.effect.bounds.Min.Y)*ew + shadow.Min.X - l.effect.bounds.Min.X
		dst := l.effect.pix[start : start+tw]
		for x, n := range columns {
			if n != 0 {
				alpha := (n + denom/2) / denom
				alpha = div255(alpha * uint32(s.Opacity))
				dst[x] = layerPremul(s.Color, uint8(alpha))
			}
		}
	}
	stats.ShadowPixels += int64(tw) * int64(th)
	blitLayer(&l.effect, body, image.Point{}, 0, 0, 255, l.effect.bounds, mode, stats)
	l.effect.indexRuns()
}
