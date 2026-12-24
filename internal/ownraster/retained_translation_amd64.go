//go:build goexperiment.simd && amd64

package ownraster

import "simd/archsimd"

func lerpLayer8(a, b, weight, inv archsimd.Uint32x8) archsimd.Uint32x8 {
	lanes := archsimd.BroadcastUint32x8(0x00ff00ff)
	half := archsimd.BroadcastUint32x8(0x00800080)
	rb := a.And(lanes).Mul(inv).Add(b.And(lanes).Mul(weight)).Add(half)
	ag := a.ShiftAllRight(8).And(lanes).Mul(inv).Add(b.ShiftAllRight(8).And(lanes).Mul(weight)).Add(half)
	return rb.ShiftAllRight(8).And(lanes).Or(ag.ShiftAllRight(8).And(lanes).ShiftAllLeft(8))
}
func bilerpLayer8(a, b, c, d, fx, invX, fy, invY archsimd.Uint32x8) archsimd.Uint32x8 {
	lanes := archsimd.BroadcastUint32x8(0x00ff00ff)
	low := archsimd.BroadcastUint32x8(0xffff)
	half := archsimd.BroadcastUint32x8(32768)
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
func filterLayerBlock8(dst, row, prev []uint32, x int, fx, fy, opacity uint8) int {
	i := 0
	wx, ix := archsimd.BroadcastUint32x8(uint32(fx)), archsimd.BroadcastUint32x8(256-uint32(fx))
	wy, iy := archsimd.BroadcastUint32x8(uint32(fy)), archsimd.BroadcastUint32x8(256-uint32(fy))
	op := archsimd.BroadcastUint32x8(uint32(opacity))
	switch {
	case fy == 0:
		for ; i+8 <= len(dst); i += 8 {
			s := lerpLayer8(archsimd.LoadUint32x8(row[x+i:]), archsimd.LoadUint32x8(row[x+i-1:]), wx, ix)
			if opacity != 255 {
				s = scaleLayer8(s, op)
			}
			overLayer8(archsimd.LoadUint32x8(dst[i:]), s).Store(dst[i:])
		}
	case fx == 0:
		for ; i+8 <= len(dst); i += 8 {
			s := lerpLayer8(archsimd.LoadUint32x8(row[x+i:]), archsimd.LoadUint32x8(prev[x+i:]), wy, iy)
			if opacity != 255 {
				s = scaleLayer8(s, op)
			}
			overLayer8(archsimd.LoadUint32x8(dst[i:]), s).Store(dst[i:])
		}
	default:
		for ; i+8 <= len(dst); i += 8 {
			s := bilerpLayer8(archsimd.LoadUint32x8(row[x+i:]), archsimd.LoadUint32x8(row[x+i-1:]), archsimd.LoadUint32x8(prev[x+i:]), archsimd.LoadUint32x8(prev[x+i-1:]), wx, ix, wy, iy)
			if opacity != 255 {
				s = scaleLayer8(s, op)
			}
			overLayer8(archsimd.LoadUint32x8(dst[i:]), s).Store(dst[i:])
		}
	}
	return i
}

func lerpLayer16(a, b, weight, inv archsimd.Uint32x16) archsimd.Uint32x16 {
	lanes := archsimd.BroadcastUint32x16(0x00ff00ff)
	half := archsimd.BroadcastUint32x16(0x00800080)
	rb := a.And(lanes).Mul(inv).Add(b.And(lanes).Mul(weight)).Add(half)
	ag := a.ShiftAllRight(8).And(lanes).Mul(inv).Add(b.ShiftAllRight(8).And(lanes).Mul(weight)).Add(half)
	return rb.ShiftAllRight(8).And(lanes).Or(ag.ShiftAllRight(8).And(lanes).ShiftAllLeft(8))
}
func bilerpLayer16(a, b, c, d, fx, invX, fy, invY archsimd.Uint32x16) archsimd.Uint32x16 {
	lanes := archsimd.BroadcastUint32x16(0x00ff00ff)
	low := archsimd.BroadcastUint32x16(0xffff)
	half := archsimd.BroadcastUint32x16(32768)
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
func filterLayerBlock16(dst, row, prev []uint32, x int, fx, fy, opacity uint8) int {
	i := 0
	wx, ix := archsimd.BroadcastUint32x16(uint32(fx)), archsimd.BroadcastUint32x16(256-uint32(fx))
	wy, iy := archsimd.BroadcastUint32x16(uint32(fy)), archsimd.BroadcastUint32x16(256-uint32(fy))
	op := archsimd.BroadcastUint32x16(uint32(opacity))
	switch {
	case fy == 0:
		for ; i+16 <= len(dst); i += 16 {
			s := lerpLayer16(archsimd.LoadUint32x16(row[x+i:]), archsimd.LoadUint32x16(row[x+i-1:]), wx, ix)
			if opacity != 255 {
				s = scaleLayer16(s, op)
			}
			overLayer16(archsimd.LoadUint32x16(dst[i:]), s).Store(dst[i:])
		}
	case fx == 0:
		for ; i+16 <= len(dst); i += 16 {
			s := lerpLayer16(archsimd.LoadUint32x16(row[x+i:]), archsimd.LoadUint32x16(prev[x+i:]), wy, iy)
			if opacity != 255 {
				s = scaleLayer16(s, op)
			}
			overLayer16(archsimd.LoadUint32x16(dst[i:]), s).Store(dst[i:])
		}
	default:
		for ; i+16 <= len(dst); i += 16 {
			s := bilerpLayer16(archsimd.LoadUint32x16(row[x+i:]), archsimd.LoadUint32x16(row[x+i-1:]), archsimd.LoadUint32x16(prev[x+i:]), archsimd.LoadUint32x16(prev[x+i-1:]), wx, ix, wy, iy)
			if opacity != 255 {
				s = scaleLayer16(s, op)
			}
			overLayer16(archsimd.LoadUint32x16(dst[i:]), s).Store(dst[i:])
		}
	}
	return i
}
func filterLayerSIMD(dst, row, prev []uint32, x int, fx, fy, opacity uint8, mode SIMDMode) int {
	i := 0
	if mode == AVX512 && len(dst) >= 32 {
		i = filterLayerBlock16(dst, row, prev, x, fx, fy, opacity)
	}
	return i + filterLayerBlock8(dst[i:], row, prev, x+i, fx, fy, opacity)
}
