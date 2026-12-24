package ownraster

// SIMDMode selects an exact integer blending implementation.
type SIMDMode uint8

// Scalar is always available. AVX2, AVX512 and NEON are opt-in native intrinsics.
const (
	Scalar SIMDMode = iota
	AVX2
	AVX512
	NEON
)

func (m SIMDMode) String() string {
	switch m {
	case Scalar:
		return "scalar"
	case AVX2:
		return "avx2"
	case AVX512:
		return "avx512"
	case NEON:
		return "neon"
	default:
		return "unknown"
	}
}

// AvailableSIMD returns only the modes available to this build and CPU.
func AvailableSIMD() []SIMDMode {
	out := []SIMDMode{Scalar}
	for _, m := range []SIMDMode{AVX2, AVX512, NEON} {
		if supportsSIMD(m) {
			out = append(out, m)
		}
	}
	return out
}

// BlendCoverage applies a coverage span with uniform source color and opacity.
// The destination is opaque, as required by Surface. Unavailable modes safely
// fall back to scalar. Coverage bytes are read only for corresponding pixels.
func BlendCoverage(dst []uint32, coverage []uint8, color uint32, opacity uint8, mode SIMDMode) {
	if len(dst) != len(coverage) {
		panic("coverage length mismatch")
	}
	if opacity == 0 {
		return
	}
	n := 0
	if mode == AVX512 && len(dst) < 32 {
		mode = AVX2
	}
	if len(dst) >= 16 && mode != Scalar && supportsSIMD(mode) {
		n = blendSIMD(dst, coverage, color, opacity, mode)
	}
	if opacity == 255 {
		for i, a := range coverage[n:] {
			dst[n+i] = blend(dst[n+i], color, a)
		}
	} else {
		for i, a := range coverage[n:] {
			dst[n+i] = blend(dst[n+i], color, uint8(div255(uint32(a)*uint32(opacity))))
		}
	}
}

// BlendUniform applies a constant coverage value; opaque spans never read old pixels.
func BlendUniform(dst []uint32, color uint32, opacity uint8, mode SIMDMode) {
	if opacity == 0 {
		return
	}
	if opacity == 255 {
		fillMode(dst, color, mode)
		return
	}
	n := 0
	if mode == AVX512 && len(dst) < 32 {
		mode = AVX2
	}
	if len(dst) >= 16 && mode != Scalar && supportsSIMD(mode) {
		n = uniformSIMD(dst, color, opacity, mode)
	}
	// Hoist the source terms and inverse alpha outside the short-span loop.
	const mask uint32 = 0x00ff00ff
	a := uint32(opacity)
	inv := 255 - a
	srcRB := (color&mask)*a + 0x00800080
	srcG := ((color >> 8) & 255) * a
	for i := n; i < len(dst); i++ {
		d := dst[i]
		rb := srcRB + (d&mask)*inv
		rb += (rb >> 8) & mask
		g := div255(srcG + ((d>>8)&255)*inv)
		dst[i] = 0xff000000 | ((rb >> 8) & mask) | g<<8
	}
}

// fillMode uses write-only vector stores for long opaque spans.
func fillMode(dst []uint32, color uint32, mode SIMDMode) {
	n := 0
	if len(dst) >= 32 && mode != Scalar && supportsSIMD(mode) {
		n = fillSIMD(dst, color|0xff000000, mode)
	}
	fillSpan(dst[n:], color)
}
