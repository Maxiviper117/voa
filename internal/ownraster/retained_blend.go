package ownraster

// Source-over with a constant premultiplied source. Hoist inverse alpha outside
// the pixel loop and use exact integer SIMD on longer spans when available.
func overLayerUniform(dst []uint32, src uint32, mode SIMDMode) {
	start := 0
	if len(dst) >= 16 && mode != Scalar {
		start = overLayerUniformSIMD(dst, src, mode)
	}
	inv := 255 - (src >> 24)
	const lanes = uint32(0x00ff00ff)
	for i := start; i < len(dst); i++ {
		d := dst[i]
		rb := (d&lanes)*inv + 0x00800080
		ag := ((d>>8)&lanes)*inv + 0x00800080
		rb += (rb >> 8) & lanes
		ag += (ag >> 8) & lanes
		dst[i] = src + (((rb >> 8) & lanes) | (((ag >> 8) & lanes) << 8))
	}
}

// Source-over with varying premultiplied source pixels, optionally scaled by
// group opacity. Caller handles the cheaper opaque-copy path beforehand.
func overLayerPixels(dst, src []uint32, opacity uint8, mode SIMDMode) {
	n := 0
	if len(dst) >= 16 && mode != Scalar {
		n = overLayerPixelsSIMD(dst, src, opacity, mode)
	}
	if opacity == 255 {
		for i := n; i < len(dst); i++ {
			dst[i] = layerOver(dst[i], src[i])
		}
	} else {
		for i := n; i < len(dst); i++ {
			dst[i] = layerOver(dst[i], scaleLayerPixel(src[i], opacity))
		}
	}
}
