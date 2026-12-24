//go:build !goexperiment.simd || (!amd64 && !arm64)

package ownraster

func overLayerUniformSIMD(dst []uint32, src uint32, mode SIMDMode) int { return 0 }

func overLayerPixelsSIMD(dst, src []uint32, opacity uint8, mode SIMDMode) int { return 0 }
