//go:build goexperiment.simd && arm64

package ownraster

import "simd/archsimd"

func quantizeSIMD(dst []int32, start int, e Edge, minX, minY float64, width int, mode SIMDMode) int {
	if mode != NEON {
		return 0
	}
	offset := archsimd.LoadFloat64x2Array(&[2]float64{.5, 1.5})
	by := archsimd.BroadcastFloat64x2(minY)
	bx := archsimd.BroadcastFloat64x2(minX)
	ax := archsimd.BroadcastFloat64x2(e.A.X)
	ay := archsimd.BroadcastFloat64x2(e.A.Y)
	dx := archsimd.BroadcastFloat64x2(e.B.X - e.A.X)
	dy := archsimd.BroadcastFloat64x2(e.B.Y - e.A.Y)
	eighth := archsimd.BroadcastFloat64x2(.125)
	eight := archsimd.BroadcastFloat64x2(8)
	half := archsimd.BroadcastFloat64x2(.5)
	zero := archsimd.BroadcastFloat64x2(0)
	limit := archsimd.BroadcastFloat64x2(float64(width * 8))
	i := 0
	var tmp [2]int64
	for ; i+2 <= len(dst); i += 2 {
		yy := archsimd.BroadcastFloat64x2(float64(start + i)).Add(offset).Mul(eighth).Add(by)
		q := yy.Sub(ay).Div(dy).Mul(dx).Add(ax).Sub(bx).Mul(eight).Sub(half)
		q.Max(zero).Min(limit).Ceil().ConvertToInt64().StoreArray(&tmp)
		dst[i], dst[i+1] = int32(tmp[0]), int32(tmp[1])
	}
	return i
}
