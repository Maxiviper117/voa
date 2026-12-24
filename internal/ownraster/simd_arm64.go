//go:build goexperiment.simd && arm64

package ownraster

import "simd/archsimd"

func supportsSIMD(m SIMDMode) bool { return m == NEON }
func blend4(d, a, srcRB, srcG archsimd.Uint32x4) archsimd.Uint32x4 {
	rbmask := archsimd.BroadcastUint32x4(0x00ff00ff)
	mask255 := archsimd.BroadcastUint32x4(255)
	inv := mask255.Sub(a)
	rb := srcRB.Mul(a).Add(d.And(rbmask).Mul(inv)).Add(archsimd.BroadcastUint32x4(0x00800080))
	rb = rb.Add(rb.ShiftAllRight(8).And(rbmask)).ShiftAllRight(8).And(rbmask)
	g := srcG.Mul(a).Add(d.ShiftAllRight(8).And(mask255).Mul(inv)).Add(archsimd.BroadcastUint32x4(128))
	g = g.Add(g.ShiftAllRight(8)).ShiftAllRight(8).ShiftAllLeft(8)
	return rb.Or(g).Or(archsimd.BroadcastUint32x4(0xff000000))
}
func blendSIMD(dst []uint32, cov []uint8, c uint32, opacity uint8, m SIMDMode) int {
	i := 0
	rb := archsimd.BroadcastUint32x4(c & 0x00ff00ff)
	g := archsimd.BroadcastUint32x4((c >> 8) & 255)
	op := archsimd.BroadcastUint32x4(uint32(opacity))
	half := archsimd.BroadcastUint32x4(128)
	for ; i+4 <= len(dst); i += 4 {
		v, _ := archsimd.LoadUint8x16Part(cov[i : i+4])
		a := v.ExtendLo8ToUint16().ExtendLo4ToUint32()
		if opacity != 255 {
			a = a.Mul(op).Add(half)
			a = a.Add(a.ShiftAllRight(8)).ShiftAllRight(8)
		}
		blend4(archsimd.LoadUint32x4(dst[i:]), a, rb, g).Store(dst[i:])
	}
	return i
}
func uniformSIMD(dst []uint32, c uint32, opacity uint8, m SIMDMode) int {
	i := 0
	a := archsimd.BroadcastUint32x4(uint32(opacity))
	rb := archsimd.BroadcastUint32x4(c & 0x00ff00ff)
	g := archsimd.BroadcastUint32x4((c >> 8) & 255)
	for ; i+4 <= len(dst); i += 4 {
		blend4(archsimd.LoadUint32x4(dst[i:]), a, rb, g).Store(dst[i:])
	}
	return i
}

func fillSIMD(dst []uint32, color uint32, mode SIMDMode) int {
	v := archsimd.BroadcastUint32x4(color)
	i := 0
	for ; i+4 <= len(dst); i += 4 {
		v.Store(dst[i:])
	}
	return i
}
