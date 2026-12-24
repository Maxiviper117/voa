//go:build goexperiment.simd && arm64

package ownraster

import "simd/archsimd"

func lerpLayer4(a, b, weight, inv archsimd.Uint32x4) archsimd.Uint32x4 {
	lanes := archsimd.BroadcastUint32x4(0x00ff00ff)
	half := archsimd.BroadcastUint32x4(0x00800080)
	rb := a.And(lanes).Mul(inv).Add(b.And(lanes).Mul(weight)).Add(half)
	ag := a.ShiftAllRight(8).And(lanes).Mul(inv).Add(b.ShiftAllRight(8).And(lanes).Mul(weight)).Add(half)
	return rb.ShiftAllRight(8).And(lanes).Or(ag.ShiftAllRight(8).And(lanes).ShiftAllLeft(8))
}
func bilerpLayer4(a, b, c, d, fx, invX, fy, invY archsimd.Uint32x4) archsimd.Uint32x4 {
	lanes := archsimd.BroadcastUint32x4(0x00ff00ff)
	low := archsimd.BroadcastUint32x4(0xffff)
	half := archsimd.BroadcastUint32x4(32768)
	rb0 := a.And(lanes).Mul(invX).Add(b.And(lanes).Mul(fx))
	rb1 := c.And(lanes).Mul(invX).Add(d.And(lanes).Mul(fx))
	ag0 := a.ShiftAllRight(8).And(lanes).Mul(invX).Add(b.ShiftAllRight(8).And(lanes).Mul(fx))
	ag1 := c.ShiftAllRight(8).And(lanes).Mul(invX).Add(d.ShiftAllRight(8).And(lanes).Mul(fx))
	blue := rb0.And(low).Mul(invY).Add(rb1.And(low).Mul(fy)).Add(half).ShiftAllRight(16)
	red := rb0.ShiftAllRight(16).Mul(invY).Add(rb1.ShiftAllRight(16).Mul(fy)).Add(half).ShiftAllRight(16)
	green := ag0.And(low).Mul(invY).Add(ag1.And(low).Mul(fy)).Add(half).ShiftAllRight(16)
	alpha := ag0.ShiftAllRight(16).Mul(invY).Add(ag1.ShiftAllRight(16).Mul(fy)).Add(half).ShiftAllRight(16)
	return blue.Or(green.ShiftAllLeft(8)).Or(red.ShiftAllLeft(16)).Or(alpha.ShiftAllLeft(24))
}
func filterLayerBlock4(dst, row, prev []uint32, x int, fx, fy, opacity uint8) int {
	i := 0
	wx, ix := archsimd.BroadcastUint32x4(uint32(fx)), archsimd.BroadcastUint32x4(256-uint32(fx))
	wy, iy := archsimd.BroadcastUint32x4(uint32(fy)), archsimd.BroadcastUint32x4(256-uint32(fy))
	op := archsimd.BroadcastUint32x4(uint32(opacity))
	switch {
	case fy == 0:
		for ; i+4 <= len(dst); i += 4 {
			s := lerpLayer4(archsimd.LoadUint32x4(row[x+i:]), archsimd.LoadUint32x4(row[x+i-1:]), wx, ix)
			if opacity != 255 {
				s = scaleLayer4(s, op)
			}
			overLayer4(archsimd.LoadUint32x4(dst[i:]), s).Store(dst[i:])
		}
	case fx == 0:
		for ; i+4 <= len(dst); i += 4 {
			s := lerpLayer4(archsimd.LoadUint32x4(row[x+i:]), archsimd.LoadUint32x4(prev[x+i:]), wy, iy)
			if opacity != 255 {
				s = scaleLayer4(s, op)
			}
			overLayer4(archsimd.LoadUint32x4(dst[i:]), s).Store(dst[i:])
		}
	default:
		for ; i+4 <= len(dst); i += 4 {
			s := bilerpLayer4(archsimd.LoadUint32x4(row[x+i:]), archsimd.LoadUint32x4(row[x+i-1:]), archsimd.LoadUint32x4(prev[x+i:]), archsimd.LoadUint32x4(prev[x+i-1:]), wx, ix, wy, iy)
			if opacity != 255 {
				s = scaleLayer4(s, op)
			}
			overLayer4(archsimd.LoadUint32x4(dst[i:]), s).Store(dst[i:])
		}
	}
	return i
}
func filterLayerSIMD(dst, row, prev []uint32, x int, fx, fy, opacity uint8, mode SIMDMode) int {
	return filterLayerBlock4(dst, row, prev, x, fx, fy, opacity)
}
