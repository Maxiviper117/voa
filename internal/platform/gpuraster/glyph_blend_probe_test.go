package gpuraster

import (
	"errors"
	"math/rand"
	"os"
	"testing"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

func TestGlyphColorGPUParity(t *testing.T) {
	const w, h = 319, 223
	g, e := OpenGlyphColorGPU(w, h)
	if e != nil {
		if errors.Is(e, ErrUnavailable) && os.Getenv("VOA_GPU_REQUIRED") == "" {
			t.Skip(e)
		}
		t.Fatal(e)
	}
	defer func() {
		if e := g.Close(); e != nil {
			t.Error(e)
		}
	}()
	rng := rand.New(rand.NewSource(2197))
	samples := make([]GlyphBlendSample, w*h)
	result := make([]uint32, w*h)
	for frame := range 5 {
		for i := range samples {
			cov := uint32(rng.Intn(1 << 24))
			if i%2 == 0 {
				a := uint32(rng.Intn(256))
				cov = a<<16 | a<<8 | a
			}
			if i%11 == 0 {
				cov = 0
			}
			if i%17 == 0 {
				cov = 0xffffff
			}
			samples[i] = GlyphBlendSample{0xff000000 | uint32(rng.Intn(1<<24)), uint32(rng.Intn(1 << 24)), cov}
		}
		if e = g.Render(samples); e != nil {
			t.Fatal(e)
		}
		if e = g.Readback(result); e != nil {
			t.Fatal(e)
		}
		for i, s := range samples {
			want := ownraster.BlendGlyphRGB(s.Destination, s.Source, uint8(s.Coverage>>16), uint8(s.Coverage>>8), uint8(s.Coverage))
			if result[i] != want {
				t.Fatalf("frame=%d pixel=%d got=%x want=%x", frame, i, result[i], want)
			}
		}
	}
	if e := g.Render(samples[:1]); e == nil {
		t.Fatal("accepted wrong length")
	}
	if e := g.Readback(result); e == nil {
		t.Fatal("readback of failed frame")
	}
	if e := g.Render(samples); e != nil {
		t.Fatal("recovery", e)
	}
	if e := g.Readback(result); e != nil {
		t.Fatal(e)
	}
	t.Logf("%s: %d actual GPU compute pixel comparisons, RGB/LCD+grayscale endpoints and arbitrary colors, all bit exact against CPU Q16 transfer tables", g.Renderer, 5*w*h)
}
