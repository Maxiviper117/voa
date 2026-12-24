//go:build !goexperiment.simd || (!amd64 && !arm64)

package ownraster

func filterLayerSIMD(dst, row, prev []uint32, x int, fx, fy, opacity uint8, mode SIMDMode) int {
	return 0
}
