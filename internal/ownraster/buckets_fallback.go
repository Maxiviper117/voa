//go:build !goexperiment.simd || (!amd64 && !arm64)

package ownraster

func quantizeSIMD(dst []int32, start int, e Edge, minX, minY float64, width int, mode SIMDMode) int {
	return 0
}
