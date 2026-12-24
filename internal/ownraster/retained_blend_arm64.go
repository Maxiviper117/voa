//go:build goexperiment.simd && arm64

package ownraster

import "simd/archsimd"

func scaleLayer4(p, a archsimd.Uint32x4) archsimd.Uint32x4 {
	lanes := archsimd.BroadcastUint32x4(0x00ff00ff)
	round := archsimd.BroadcastUint32x4(0x00800080)
	rb := p.And(lanes).Mul(a).Add(round)
	ag := p.ShiftAllRight(8).And(lanes).Mul(a).Add(round)
	rb = rb.Add(rb.ShiftAllRight(8).And(lanes)).ShiftAllRight(8).And(lanes)
	ag = ag.Add(ag.ShiftAllRight(8).And(lanes)).ShiftAllRight(8).And(lanes)
	return rb.Or(ag.ShiftAllLeft(8))
}
func overLayer4(d, s archsimd.Uint32x4) archsimd.Uint32x4 {
	inv := archsimd.BroadcastUint32x4(255).Sub(s.ShiftAllRight(24))
	return s.Add(scaleLayer4(d, inv))
}
func overLayerUniformSIMD(dst []uint32, src uint32, mode SIMDMode) int {
	i := 0
	{
		s := archsimd.BroadcastUint32x4(src)
		inv := archsimd.BroadcastUint32x4(255 - (src >> 24))
		for ; i+4 <= len(dst); i += 4 {
			s.Add(scaleLayer4(archsimd.LoadUint32x4(dst[i:]), inv)).Store(dst[i:])
		}
	}
	return i
}
func overLayerPixelsSIMD(dst, src []uint32, opacity uint8, mode SIMDMode) int {
	i := 0
	{
		op := archsimd.BroadcastUint32x4(uint32(opacity))
		for ; i+4 <= len(dst); i += 4 {
			s := archsimd.LoadUint32x4(src[i:])
			if opacity != 255 {
				s = scaleLayer4(s, op)
			}
			overLayer4(archsimd.LoadUint32x4(dst[i:]), s).Store(dst[i:])
		}
	}
	return i
}
