//go:build (linux || (windows && amd64)) && !sdl3gpu

package main

import (
	"math"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform"
	"github.com/Maxiviper117/voa/ui"
)

func TestIncrementalNativeSurface(t *testing.T) {
	if os.Getenv("VOA_INCREMENTAL_NATIVE") == "" {
		t.Skip("VOA_INCREMENTAL_NATIVE=1")
	}
	const w, h, n = 1920, 1080, 10000
	const bg = 0x101827
	win, atlas, e := ui.OpenRenderer("incremental init", 1, 1, ui.Auto)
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
	tile := 32
	if v := os.Getenv("VOA_INCREMENTAL_TILE"); v != "" {
		tile, _ = strconv.Atoi(v)
	}
	inc, e := ownraster.NewIncrementalGeometry(w, h, tile, 4, bg)
	if e != nil {
		t.Fatal(e)
	}
	defer inc.Close()
	full, e := ownraster.NewDynamicComposer(w, h, 64, 4, ownraster.DynamicStaged, ownraster.CoverageSIMDBuckets)
	if e != nil {
		t.Fatal(e)
	}
	defer full.Close()
	ops := make([]ownraster.CurveDraw, n)
	edits := make([]ownraster.GeometryEdit, n)
	makeDraw := func(i, frame int) ownraster.CurveDraw {
		phase := float64(frame)*.31 + float64(i)*.07
		sn, cs := math.Sincos(phase)
		x, y := (float64(i%134)+.5)*w/134+sn*4, (float64(i/134)+.5)*h/75+cs*3
		r := 7 + sn*2
		p := func(a, b float64) ownraster.Point { return ownraster.Point{X: a, Y: b} }
		commands := []ownraster.CurveCommand{
			{Verb: ownraster.CurveMove, A: p(x+r, y)},
			{Verb: ownraster.CurveCubic, A: p(x+r, y+r), B: p(x-r, y+r), C: p(x-r, y)},
			{Verb: ownraster.CurveCubic, A: p(x-r, y-r), B: p(x+r, y-r), C: p(x+r, y)},
			{Verb: ownraster.CurveClose},
		}
		return ownraster.CurveDraw{Commands: commands, Rule: ownraster.NonZero, Color: uint32(0x58c7df + (i%100)*320), Opacity: uint8(150 + i%106)}
	}
	for i := range ops {
		ops[i] = makeDraw(i, 0)
		edits[i] = ownraster.GeometryEdit{Key: uint64(i), Kind: ownraster.GeometryUpsert, Draw: ops[i]}
	}
	modes := ownraster.AvailableSIMD()
	mode := modes[len(modes)-1]
	d, e := inc.Apply(edits, bg, mode)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = target.Present(inc.Frame(), d.Tiles); e != nil {
		t.Fatal(e)
	}
	ref := ownraster.New(w, h)
	var timings []time.Duration
	var copyBytes int64
	for frame := range 48 {
		for j := range 10 {
			i := (frame*137 + j*7919) % n
			ops[i] = makeDraw(i, frame+1)
			edits[j] = ownraster.GeometryEdit{Key: uint64(i), Kind: ownraster.GeometryUpsert, Draw: ops[i]}
		}
		start := time.Now()
		damage, err := inc.Apply(edits[:10], bg, mode)
		if err != nil {
			t.Fatal(err)
		}
		copied, err := target.Present(inc.Frame(), damage.Tiles)
		if err != nil {
			t.Fatal(err)
		}
		elapsed := time.Since(start)
		if damage.Compiled != 10 || copied != damage.RepaintedPixels*4 {
			t.Fatal("incorrect damage transfer", damage, copied)
		}
		if err = full.RenderCurves(ref, ops, bg, mode); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(ref.Pixels, inc.Frame().Pixels) {
			t.Fatal("full renderer mismatch", frame)
		}
		if err = target.Verify(ref); err != nil {
			t.Fatal(err)
		}
		if frame >= 8 {
			timings = append(timings, elapsed)
			copyBytes += int64(copied)
		}
	}
	slices.Sort(timings)
	t.Logf("40 actual SDL software window-surface updates: 10/10000 moving curves, tile=%d mode=%s p50=%s p95=%s p99=%s mean dirty bytes/frame=%d (%.2f%% of full); exact native RGB all frames", tile, mode, timings[19], timings[37], timings[39], copyBytes/40, 100*float64(copyBytes)/float64(40*w*h*4))
	d, e = inc.Apply(nil, bg, mode)
	if e != nil {
		t.Fatal(e)
	}
	if copied, e := target.Present(inc.Frame(), d.Tiles); e != nil || copied != 0 {
		t.Fatal("idle transfer", copied, e)
	}
}
