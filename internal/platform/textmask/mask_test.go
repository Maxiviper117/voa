package textmask

import (
	"math"
	"slices"
	"testing"
)

func TestMaskTransfer(t *testing.T) {
	pixels := []uint32{0x00ffaacc, 0x80ff0000, 0xff123456, 0x01ffffff}
	a, e := ARGB(2, 2, pixels)
	if e != nil {
		t.Fatal(e)
	}
	b, e := Alpha(2, 2, []byte{0, 128, 255, 1})
	if e != nil || !slices.Equal(a.Alpha, b.Alpha) || a.StorageBytes() != b.StorageBytes() {
		t.Fatal(a, b, e)
	}
	for _, d := range [][2]int{{-1, 2}, {16385, 1}, {16384, 16384}, {math.MaxInt, 2}, {2, 2}} {
		if _, e := Alpha(d[0], d[1], []byte{0}); e == nil {
			t.Fatal("invalid mask accepted", d)
		}
	}
	if m, e := Alpha(0, 0, nil); e != nil || m != nil {
		t.Fatal(m, e)
	}
}
func TestPhasePlacement(t *testing.T) {
	for n := -8192; n <= 8192; n++ {
		x := float64(n) / 97
		ix, iy, phase := Placement(x, -1.6, false)
		if phase > 3 || iy != -2 || math.Abs(float64(ix)+float64(phase)/4-x) > .12500001 {
			t.Fatal(x, ix, iy, phase)
		}
		m, _, p := Placement(x, 0, true)
		if p != 0 || math.Abs(float64(m)-x) > .5000001 {
			t.Fatal(x, m, p)
		}
	}
}
