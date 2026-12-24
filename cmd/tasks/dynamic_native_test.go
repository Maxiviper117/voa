//go:build (linux || (windows && amd64)) && !sdl3gpu

package main

import (
	"encoding/json"
	"image"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform"
	"github.com/Maxiviper117/voa/ui"
)

func TestRapidNativeSurface(t *testing.T) {
	name := os.Getenv("VOA_RAPID_NATIVE")
	if name == "" {
		t.Skip("VOA_RAPID_NATIVE=fixture.json")
	}
	var scene struct {
		Width, Height int
		Frames        [][]ownraster.CurveDraw
	}
	file, e := os.Open(name)
	if e != nil {
		t.Fatal(e)
	}
	if e = json.NewDecoder(file).Decode(&scene); e != nil {
		t.Fatal(e)
	}
	file.Close()
	w, h := scene.Width, scene.Height
	if len(scene.Frames) < 2 {
		t.Fatal("need changing frames")
	}
	// Use the unoptimized scalar row coverage reference, separate target.
	ref := ownraster.New(w, h)
	scalar, e := ownraster.NewDynamicComposer(w, h, 64, 1, ownraster.DynamicStaged, ownraster.CoverageRows)
	if e != nil {
		t.Fatal(e)
	}
	defer scalar.Close()
	refs := make([]*ownraster.Surface, len(scene.Frames))
	for i, ops := range scene.Frames {
		if e := scalar.RenderCurves(ref, ops, 0x101827, ownraster.Scalar); e != nil {
			t.Fatal(e)
		}
		refs[i] = ownraster.New(w, h)
		copy(refs[i].Pixels, ref.Pixels)
		if i > 0 && slices.Equal(refs[i-1].Pixels, refs[i].Pixels) {
			t.Fatal("identical consecutive frames")
		}
	}
	win, atlas, e := ui.OpenRenderer("rapid geometry init", 1, 1, ui.Auto)
	if e != nil {
		t.Fatal(e)
	}
	defer win.Close()
	defer atlas.Close()
	target, e := platform.OpenOwnWindowSurface(w, h)
	if e != nil {
		t.Fatal(e)
	}
	defer target.Close()
	c, e := ownraster.NewDynamicComposer(w, h, 64, 4, ownraster.DynamicStaged, ownraster.CoverageSIMDBuckets)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	modes := ownraster.AvailableSIMD()
	mode := modes[len(modes)-1]
	full := []image.Rectangle{image.Rect(0, 0, w, h)}
	render := func(i int) {
		if _, e := target.Render(w, h, func(f *ownraster.Surface, _ bool) ([]image.Rectangle, error) {
			return full, c.RenderCurves(f, scene.Frames[i], 0x101827, mode)
		}); e != nil {
			t.Fatal(e)
		}
	}
	for i := range 24 {
		render(i % len(scene.Frames))
	}
	var samples [80]time.Duration
	for i := range samples {
		j := i % len(scene.Frames)
		start := time.Now()
		render(j)
		samples[i] = time.Since(start)
		if e := target.Verify(refs[j]); e != nil {
			t.Fatal(e)
		}
	}
	slices.Sort(samples[:])
	t.Logf("native %dx%d curves=%d mode=%s workers=4, 80 full changing frames p50=%v p95=%v p99=%v; exact native RGB every frame", w, h, len(scene.Frames[0]), mode, samples[39], samples[75], samples[78])
}
