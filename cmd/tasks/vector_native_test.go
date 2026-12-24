//go:build (linux || (windows && amd64)) && !sdl3gpu

package main

import (
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform"
	"github.com/Maxiviper117/voa/ui"
)

func TestDenseVectorNative(t *testing.T) {
	name := os.Getenv("VOA_VECTOR_NATIVE")
	if name == "" {
		t.Skip("VOA_VECTOR_NATIVE=fixture.json")
	}
	var scene struct {
		Width, Height int
		Shapes        []struct {
			Edges   []ownraster.Edge
			Color   uint32
			Opacity uint8
			Rule    ownraster.FillRule
		}
	}
	in, e := os.Open(name)
	if e != nil {
		t.Fatal(e)
	}
	if e = json.NewDecoder(in).Decode(&scene); e != nil {
		t.Fatal(e)
	}
	in.Close()
	w, h := scene.Width, scene.Height
	refFile, e := os.Open(strings.TrimSuffix(name, ".json") + ".png")
	if e != nil {
		t.Fatal(e)
	}
	img, e := png.Decode(refFile)
	refFile.Close()
	if e != nil {
		t.Fatal(e)
	}
	ref := ownraster.New(w, h)
	for y := range h {
		for x := range w {
			r, g, b, _ := img.At(x, y).RGBA()
			ref.Pixels[y*w+x] = 0xff000000 | r>>8<<16 | g>>8<<8 | b>>8
		}
	}
	var workspace ownraster.CoverageWorkspace
	var ops []ownraster.DrawOp
	for _, s := range scene.Shapes {
		var path ownraster.Path
		var prev ownraster.Point
		minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for i, edge := range s.Edges {
			if i == 0 || prev != edge.A {
				path.MoveTo(edge.A.X, edge.A.Y)
			}
			path.LineTo(edge.B.X, edge.B.Y)
			prev = edge.B
			for _, p := range [2]ownraster.Point{edge.A, edge.B} {
				minX = min(minX, p.X)
				minY = min(minY, p.Y)
				maxX = max(maxX, p.X)
				maxY = max(maxY, p.Y)
			}
		}
		path.Close()
		b := image.Rect(int(math.Floor(minX)), int(math.Floor(minY)), int(math.Ceil(maxX)), int(math.Ceil(maxY))).Intersect(image.Rect(0, 0, w, h))
		if b.Empty() {
			continue
		}
		m := &ownraster.StripMask{}
		workspace.Compile(&path, b, s.Rule, m)
		ops = append(ops, ownraster.DrawOp{Mask: m, X: b.Min.X, Y: b.Min.Y, Color: s.Color, Opacity: s.Opacity})
	}
	win, atlas, e := ui.OpenRenderer("dense native init", 1, 1, ui.Auto)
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
	full := []image.Rectangle{image.Rect(0, 0, w, h)}
	modes := ownraster.AvailableSIMD()
	mode := modes[len(modes)-1]
	workers, _ := strconv.Atoi(os.Getenv("VOA_VECTOR_WORKERS"))
	if workers < 1 {
		workers = 4
	}
	for _, tiles := range []bool{false, true} {
		for _, cull := range []bool{false, true} {
			var render func(*ownraster.Surface, uint32, ownraster.SIMDMode) error
			var closeComposer func()
			if tiles {
				c, e := ownraster.NewTileComposer(w, h, 128, workers, ops, cull)
				if e != nil {
					t.Fatal(e)
				}
				render = c.Render
				closeComposer = c.Close
			} else {
				c, e := ownraster.NewComposer(w, h, workers, ops, cull)
				if e != nil {
					t.Fatal(e)
				}
				render = c.Render
				closeComposer = c.Close
			}
			frame := func() {
				if _, e := target.Render(w, h, func(f *ownraster.Surface, _ bool) ([]image.Rectangle, error) { return full, render(f, 0x101827, mode) }); e != nil {
					t.Fatal(e)
				}
			}
			for range 4 {
				frame()
			}
			if e := target.Verify(ref); e != nil {
				t.Fatal(e)
			}
			var times [30]time.Duration
			for i := range times {
				start := time.Now()
				frame()
				times[i] = time.Since(start)
			}
			if e := target.Verify(ref); e != nil {
				t.Fatal(e)
			}
			slices.Sort(times[:])
			t.Logf("scene=%s tiles=%v cull=%v mode=%s workers=%d p50=%v p95=%v p99=%v exact native framebuffer", name, tiles, cull, mode, workers, times[14], times[27], times[28])
			closeComposer()
		}
	}
}
