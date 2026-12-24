//go:build goexperiment.simd && amd64

package ownraster

import "simd/archsimd"

func supportsSIMD(m SIMDMode) bool {
	switch m {
	case AVX2:
		return archsimd.X86.AVX2()
	case AVX512:
		return archsimd.X86.AVX512()
	default:
		return false
	}
}

// Distinct 16-bit red/blue lanes in each 32-bit element keep exact rounding.
func blend8(d, a, srcRB, srcG archsimd.Uint32x8) archsimd.Uint32x8 {
	rbmask := archsimd.BroadcastUint32x8(0x00ff00ff)
	mask255 := archsimd.BroadcastUint32x8(255)
	inv := mask255.Sub(a)
	rb := srcRB.Mul(a).Add(d.And(rbmask).Mul(inv)).Add(archsimd.BroadcastUint32x8(0x00800080))
	rb = rb.Add(rb.ShiftAllRight(8).And(rbmask)).ShiftAllRight(8).And(rbmask)
	g := srcG.Mul(a).Add(d.ShiftAllRight(8).And(mask255).Mul(inv)).Add(archsimd.BroadcastUint32x8(128))
	g = g.Add(g.ShiftAllRight(8)).ShiftAllRight(8).ShiftAllLeft(8)
	return rb.Or(g).Or(archsimd.BroadcastUint32x8(0xff000000))
}
func blend16(d, a, srcRB, srcG archsimd.Uint32x16) archsimd.Uint32x16 {
	rbmask := archsimd.BroadcastUint32x16(0x00ff00ff)
	mask255 := archsimd.BroadcastUint32x16(255)
	inv := mask255.Sub(a)
	rb := srcRB.Mul(a).Add(d.And(rbmask).Mul(inv)).Add(archsimd.BroadcastUint32x16(0x00800080))
	rb = rb.Add(rb.ShiftAllRight(8).And(rbmask)).ShiftAllRight(8).And(rbmask)
	g := srcG.Mul(a).Add(d.ShiftAllRight(8).And(mask255).Mul(inv)).Add(archsimd.BroadcastUint32x16(128))
	g = g.Add(g.ShiftAllRight(8)).ShiftAllRight(8).ShiftAllLeft(8)
	return rb.Or(g).Or(archsimd.BroadcastUint32x16(0xff000000))
}
func blendSIMD(dst []uint32, cov []uint8, c uint32, opacity uint8, m SIMDMode) int {
	i := 0
	if m == AVX512 {
		srcRB := archsimd.BroadcastUint32x16(c & 0x00ff00ff)
		srcG := archsimd.BroadcastUint32x16((c >> 8) & 255)
		op := archsimd.BroadcastUint32x16(uint32(opacity))
		half := archsimd.BroadcastUint32x16(128)
		for ; i+16 <= len(dst); i += 16 {
			a := archsimd.LoadUint8x16(cov[i:]).ExtendToUint32()
			if opacity != 255 {
				a = a.Mul(op).Add(half)
				a = a.Add(a.ShiftAllRight(8)).ShiftAllRight(8)
			}
			blend16(archsimd.LoadUint32x16(dst[i:]), a, srcRB, srcG).Store(dst[i:])
		}
	}
	// AVX2 also handles the tail of the wider kernel.
	srcRB := archsimd.BroadcastUint32x8(c & 0x00ff00ff)
	srcG := archsimd.BroadcastUint32x8((c >> 8) & 255)
	op := archsimd.BroadcastUint32x8(uint32(opacity))
	half := archsimd.BroadcastUint32x8(128)
	for ; i+8 <= len(dst); i += 8 {
		v, _ := archsimd.LoadUint8x16Part(cov[i : i+8])
		a := v.ExtendLo8ToUint32()
		if opacity != 255 {
			a = a.Mul(op).Add(half)
			a = a.Add(a.ShiftAllRight(8)).ShiftAllRight(8)
		}
		blend8(archsimd.LoadUint32x8(dst[i:]), a, srcRB, srcG).Store(dst[i:])
	}
	return i
}
func uniformSIMD(dst []uint32, c uint32, opacity uint8, m SIMDMode) int {
	i := 0
	if m == AVX512 {
		a := archsimd.BroadcastUint32x16(uint32(opacity))
		rb := archsimd.BroadcastUint32x16(c & 0x00ff00ff)
		g := archsimd.BroadcastUint32x16((c >> 8) & 255)
		for ; i+16 <= len(dst); i += 16 {
			blend16(archsimd.LoadUint32x16(dst[i:]), a, rb, g).Store(dst[i:])
		}
	}
	a := archsimd.BroadcastUint32x8(uint32(opacity))
	rb := archsimd.BroadcastUint32x8(c & 0x00ff00ff)
	g := archsimd.BroadcastUint32x8((c >> 8) & 255)
	for ; i+8 <= len(dst); i += 8 {
		blend8(archsimd.LoadUint32x8(dst[i:]), a, rb, g).Store(dst[i:])
	}
	return i
}

func fillSIMD(dst []uint32, color uint32, mode SIMDMode) int {
	i := 0
	if mode == AVX512 {
		v := archsimd.BroadcastUint32x16(color)
		for ; i+16 <= len(dst); i += 16 {
			v.Store(dst[i:])
		}
	}
	v := archsimd.BroadcastUint32x8(color)
	for ; i+8 <= len(dst); i += 8 {
		v.Store(dst[i:])
	}
	return i
}
