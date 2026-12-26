package rendergeo

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"
)

func TestColorABI(t *testing.T) {
	for i := 0; i < 256; i++ {
		if Byte(FromByte(uint8(i))) != uint8(i) {
			t.Fatal(i)
		}
		v := New(1.25, -2.5, .125, .75, uint32(i)<<16|uint32(255-i)<<8|0x85)
		if v.RGB() != uint32(i)<<16|uint32(255-i)<<8|0x85 || v.Color.A != ChannelMax {
			t.Fatal(v)
		}
	}
	expected := uintptr(20)
	if ChannelMax == 1 {
		expected = 32
	}
	if unsafe.Sizeof(Vertex{}) != expected || unsafe.Alignof(Vertex{}) != 4 || unsafe.Sizeof(Index(0)) != 4 {
		t.Fatal("vertex ABI drift")
	}
}
func TestPoseBitExact(t *testing.T) {
	rng := rand.New(rand.NewPCG(17, 31))
	for i := 0; i < 100000; i++ {
		x, y := rng.Float64()*4000-2000, rng.Float64()*4000-2000
		cx, cy := rng.Float64()*800, rng.Float64()*800
		dx, dy := rng.Float64()*200-100, rng.Float64()*200-100
		scale, angle, opacity := rng.Float64()*3, rng.Float64()*6-3, rng.Float64()*1.5-.25
		original := New(x, y, rng.Float64(), rng.Float64(), rng.Uint32()&0xffffff)
		original.Color.A = FromByte(uint8(rng.Uint32()))
		reference := original
		// Legacy expressions: independently emulate the former native C-backed
		// vertex transform and channel rounding, including fractional alpha.
		sn, cs := math.Sincos(angle)
		xx, yy := (float64(original.Position.X)-cx)*scale, (float64(original.Position.Y)-cy)*scale
		reference.Position.X = float32(cx + xx*cs - yy*sn + dx)
		reference.Position.Y = float32(cy + xx*sn + yy*cs + dy)
		alpha := float64(original.Color.A) / ChannelMax * max(0, min(1, opacity))
		reference.Color.A = Channel(float64(uint8(math.Round(255*alpha))) * ChannelMax / 255)
		vertices := []Vertex{original}
		Apply(vertices, cx, cy, dx, dy, scale, angle, opacity)
		if vertices[0] != reference {
			t.Fatalf("sample %d: %v != %v", i, vertices[0], reference)
		}
	}
}
func TestPoseRange(t *testing.T) {
	v := []Vertex{New(0, 0, 0, 0, 0x123456), New(10, 20, 1, 1, 0x456789), New(30, 40, 0, 1, 0x000000)}
	before := slices.Clone(v)
	Apply(v[1:2], 0, 0, 3, 5, 1, 0, .5)
	if v[0] != before[0] || v[2] != before[2] || v[1].Position != (Point{13, 25}) || v[1].TexCoord != before[1].TexCoord || Byte(v[1].Color.A) != 128 {
		t.Fatal(v)
	}
}
func BenchmarkApplyPose(b *testing.B) {
	vertices := make([]Vertex, 1_000_000)
	for i := range vertices {
		vertices[i] = New(float64(i%1920), float64(i%1080), .5, .5, 0xaabbcc)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		Apply(vertices, 960, 540, .1, .2, 1, 0, 1)
	}
}
