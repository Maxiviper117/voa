//go:build goexperiment.simd && amd64

package ownraster

import "simd/archsimd"

func scaleLayer8(p, a archsimd.Uint32x8) archsimd.Uint32x8 {
	lanes := archsimd.BroadcastUint32x8(0x00ff00ff)
	round := archsimd.BroadcastUint32x8(0x00800080)
	rb := p.And(lanes).Mul(a).Add(round)
	ag := p.ShiftAllRight(8).And(lanes).Mul(a).Add(round)
	rb = rb.Add(rb.ShiftAllRight(8).And(lanes)).ShiftAllRight(8).And(lanes)
	ag = ag.Add(ag.ShiftAllRight(8).And(lanes)).ShiftAllRight(8).And(lanes)
	return rb.Or(ag.ShiftAllLeft(8))
}
func overLayer8(d, s archsimd.Uint32x8) archsimd.Uint32x8 {
	inv := archsimd.BroadcastUint32x8(255).Sub(s.ShiftAllRight(24))
	return s.Add(scaleLayer8(d, inv))
}
func scaleLayer16(p, a archsimd.Uint32x16) archsimd.Uint32x16 {
	lanes := archsimd.BroadcastUint32x16(0x00ff00ff)
	round := archsimd.BroadcastUint32x16(0x00800080)
	rb := p.And(lanes).Mul(a).Add(round)
	ag := p.ShiftAllRight(8).And(lanes).Mul(a).Add(round)
	rb = rb.Add(rb.ShiftAllRight(8).And(lanes)).ShiftAllRight(8).And(lanes)
	ag = ag.Add(ag.ShiftAllRight(8).And(lanes)).ShiftAllRight(8).And(lanes)
	return rb.Or(ag.ShiftAllLeft(8))
}
func overLayer16(d, s archsimd.Uint32x16) archsimd.Uint32x16 {
	inv := archsimd.BroadcastUint32x16(255).Sub(s.ShiftAllRight(24))
	return s.Add(scaleLayer16(d, inv))
}
func overLayerUniformSIMD(dst []uint32, src uint32, mode SIMDMode) int {
	i := 0
	if mode == AVX512 && len(dst) >= 32 {
		s := archsimd.BroadcastUint32x16(src)
		inv := archsimd.BroadcastUint32x16(255 - (src >> 24))
		for ; i+16 <= len(dst); i += 16 {
			s.Add(scaleLayer16(archsimd.LoadUint32x16(dst[i:]), inv)).Store(dst[i:])
		}
	}
	{
		s := archsimd.BroadcastUint32x8(src)
		inv := archsimd.BroadcastUint32x8(255 - (src >> 24))
		for ; i+8 <= len(dst); i += 8 {
			s.Add(scaleLayer8(archsimd.LoadUint32x8(dst[i:]), inv)).Store(dst[i:])
		}
	}
	return i
}
func overLayerPixelsSIMD(dst, src []uint32, opacity uint8, mode SIMDMode) int {
	i := 0
	if mode == AVX512 && len(dst) >= 32 {
		op := archsimd.BroadcastUint32x16(uint32(opacity))
		for ; i+16 <= len(dst); i += 16 {
			s := archsimd.LoadUint32x16(src[i:])
			if opacity != 255 {
				s = scaleLayer16(s, op)
			}
			overLayer16(archsimd.LoadUint32x16(dst[i:]), s).Store(dst[i:])
		}
	}
	{
		op := archsimd.BroadcastUint32x8(uint32(opacity))
		for ; i+8 <= len(dst); i += 8 {
			s := archsimd.LoadUint32x8(src[i:])
			if opacity != 255 {
				s = scaleLayer8(s, op)
			}
			overLayer8(archsimd.LoadUint32x8(dst[i:]), s).Store(dst[i:])
		}
	}
	return i
}
