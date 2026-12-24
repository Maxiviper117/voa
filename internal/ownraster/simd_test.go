package ownraster

import (
	"math/rand"
	"slices"
	"testing"
)

func TestSIMDExact(t *testing.T) {
	rng := rand.New(rand.NewSource(2026))
	for _, mode := range AvailableSIMD() {
		t.Run(mode.String(), func(t *testing.T) {
			for i := range 2000 {
				n := rng.Intn(513)
				shift := rng.Intn(16)
				buf := make([]uint32, n+32)
				a := make([]uint8, n+32)
				for j := range buf {
					buf[j] = rng.Uint32() | 0xff000000
					a[j] = uint8(rng.Intn(256))
				}
				want := slices.Clone(buf)
				c := rng.Uint32() & 0xffffff
				op := uint8(rng.Intn(256))
				if i%4 == 0 {
					op = 255
				}
				for j := 0; j < n; j++ {
					want[shift+j] = slowBlend(want[shift+j], c, uint8((uint32(a[shift+j])*uint32(op)+127)/255))
				}
				BlendCoverage(buf[shift:shift+n], a[shift:shift+n], c, op, mode)
				if !slices.Equal(buf, want) {
					t.Fatalf("coverage mismatch mode=%s n=%d offset=%d op=%d", mode, n, shift, op)
				}
				for j := 0; j < n; j++ {
					want[shift+j] = slowBlend(want[shift+j], c, op)
				}
				BlendUniform(buf[shift:shift+n], c, op, mode)
				if !slices.Equal(buf, want) {
					t.Fatalf("uniform mismatch mode=%s n=%d offset=%d op=%d", mode, n, shift, op)
				}
			}
		})
	}
}
func BenchmarkSIMDBlending(b *testing.B) {
	for _, m := range AvailableSIMD() {
		b.Run(m.String()+"/coverage", func(b *testing.B) {
			n := 16384
			dst := make([]uint32, n)
			a := make([]uint8, n)
			for i := range dst {
				dst[i] = 0xff123456
				a[i] = uint8(i * 91)
			}
			b.SetBytes(int64(n * 4))
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				BlendCoverage(dst, a, 0x897653, 185, m)
			}
		})
		b.Run(m.String()+"/uniform", func(b *testing.B) {
			n := 16384
			dst := make([]uint32, n)
			for i := range dst {
				dst[i] = 0xff123456
			}
			b.SetBytes(int64(n * 4))
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				BlendUniform(dst, 0x897653, 185, m)
			}
		})
	}
}
