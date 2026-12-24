//go:build !goexperiment.simd || (!amd64 && !arm64)

package ownraster

func supportsSIMD(m SIMDMode) bool                                               { return false }
func blendSIMD(dst []uint32, a []uint8, c uint32, opacity uint8, m SIMDMode) int { return 0 }
func uniformSIMD(dst []uint32, c uint32, opacity uint8, m SIMDMode) int          { return 0 }

func fillSIMD(dst []uint32, color uint32, mode SIMDMode) int { return 0 }
