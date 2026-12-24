//go:build linux && cgo

package gpuraster

import (
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

func TestGlyphVariantPerf(t *testing.T) {
	if os.Getenv("VOA_GLYPH_BENCH") == "" {
		t.Skip("set VOA_GLYPH_BENCH=1")
	}
	f := readFixture(t)
	cache, e := NewGlyphCache(outlinesOf(f), 12)
	if e != nil {
		t.Fatal(e)
	}
	const w, h = 320, 180
	const frames = 10
	scenes := make([][]GlyphDraw, frames+2)
	for i := range scenes {
		for row := 0; row < 3; row++ {
			scenes[i] = append(scenes[i], textDraws(f, "Voa Agile 0123", 10.1, 34.2+float64(row)*46, 24.+math.Sin(float64(i)*.2)*4, float64(i)*.017-.09, 0xffdce9f7)...)
		}
	}
	reference := make([][]uint32, len(scenes))
	for _, v := range []struct{ name, source string }{{"naive analytical", glyphNaiveSource}, {"classified analytical", glyphClassifiedSource}, {"screen subscanline", glyphUnsharedSource}, {"shared curve subscanline", glyphSource}} {
		t.Run(v.name, func(t *testing.T) {
			g, e := openGlyphSource(w, h, cache, v.source)
			if e != nil {
				t.Fatal(e)
			}
			defer g.Close()
			dst := ownraster.New(w, h)
			var times []time.Duration
			var st GlyphStats
			for i, draws := range scenes {
				now := time.Now()
				st, e = g.Render(draws, bg)
				if e != nil {
					t.Fatal(e)
				}
				elapsed := time.Since(now)
				if e = g.Readback(dst.Pixels); e != nil {
					t.Fatal(e)
				}
				if reference[i] == nil {
					reference[i] = slices.Clone(dst.Pixels)
				} else if !slices.Equal(reference[i], dst.Pixels) {
					t.Fatal("classified coverage differs from naive", i)
				}
				if i >= 2 {
					times = append(times, elapsed)
				}
			}
			t.Logf("%s, %d instances, %d warm frames median %s p95 %s, persistent cache %d B, instance/tile upload %d B", v.name, st.Instances, frames, median(times), times[len(times)-1], st.CacheBytes, st.FrameUploadBytes)
		})
	}
}
