//go:build goexperiment.simd && amd64

package ownraster

import "simd/archsimd"

func quantizeSIMD(dst []int32, start int, e Edge, minX, minY float64, width int, mode SIMDMode) int {
	i := 0
	if mode == AVX512 {
		offset := archsimd.LoadFloat64x8Array(&[8]float64{.5, 1.5, 2.5, 3.5, 4.5, 5.5, 6.5, 7.5})
		by := archsimd.BroadcastFloat64x8(minY)
		bx := archsimd.BroadcastFloat64x8(minX)
		ax := archsimd.BroadcastFloat64x8(e.A.X)
		ay := archsimd.BroadcastFloat64x8(e.A.Y)
		dx := archsimd.BroadcastFloat64x8(e.B.X - e.A.X)
		dy := archsimd.BroadcastFloat64x8(e.B.Y - e.A.Y)
		eighth := archsimd.BroadcastFloat64x8(.125)
		eight := archsimd.BroadcastFloat64x8(8)
		half := archsimd.BroadcastFloat64x8(.5)
		zero := archsimd.BroadcastFloat64x8(0)
		limit := archsimd.BroadcastFloat64x8(float64(width * 8))
		for ; i+8 <= len(dst); i += 8 {
			yy := archsimd.BroadcastFloat64x8(float64(start + i)).Add(offset).Mul(eighth).Add(by)
			q := yy.Sub(ay).Div(dy).Mul(dx).Add(ax).Sub(bx).Mul(eight).Sub(half)
			q.Max(zero).Min(limit).CeilScaled(0).ConvertToInt32().Store(dst[i:])
		}
		return i
	}
	if mode == AVX2 {
		offset := archsimd.LoadFloat64x4Array(&[4]float64{.5, 1.5, 2.5, 3.5})
		by := archsimd.BroadcastFloat64x4(minY)
		bx := archsimd.BroadcastFloat64x4(minX)
		ax := archsimd.BroadcastFloat64x4(e.A.X)
		ay := archsimd.BroadcastFloat64x4(e.A.Y)
		dx := archsimd.BroadcastFloat64x4(e.B.X - e.A.X)
		dy := archsimd.BroadcastFloat64x4(e.B.Y - e.A.Y)
		eighth := archsimd.BroadcastFloat64x4(.125)
		eight := archsimd.BroadcastFloat64x4(8)
		half := archsimd.BroadcastFloat64x4(.5)
		zero := archsimd.BroadcastFloat64x4(0)
		limit := archsimd.BroadcastFloat64x4(float64(width * 8))
		for ; i+4 <= len(dst); i += 4 {
			yy := archsimd.BroadcastFloat64x4(float64(start + i)).Add(offset).Mul(eighth).Add(by)
			q := yy.Sub(ay).Div(dy).Mul(dx).Add(ax).Sub(bx).Mul(eight).Sub(half)
			q.Max(zero).Min(limit).Ceil().ConvertToInt32().Store(dst[i:])
		}
	}
	return i
}
