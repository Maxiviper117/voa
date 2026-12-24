//go:build linux && voa_alloc_probe

package main

import (
	"image"
	"os"
	"strconv"
	"testing"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform"
	"github.com/Maxiviper117/voa/ui"
)

func TestNativeAllocatorProbe(t *testing.T) {
	if os.Getenv("VOA_NATIVE_PROBE") == "" {
		t.Skip("VOA_NATIVE_PROBE=1")
	}
	if !platform.PrepareOwnNativeProbe() {
		t.Fatal("preload missing")
	}
	w, a, e := ui.OpenRenderer("native allocator probe", stressWidth, stressHeight, ui.Auto)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	defer a.Close()
	p := platform.NewOwnPainter(a)
	p.EnablePooledShaping()
	defer p.Close()
	r := newPackedRaster(p, 1)
	defer r.close()
	if e = r.prepareTemplates(); e != nil {
		t.Fatal(e)
	}
	direct, e := platform.OpenOwnWindowSurface(stressWidth, stressHeight)
	if e != nil {
		t.Fatal(e)
	}
	defer direct.Close()
	n, _ := strconv.Atoi(os.Getenv("VOA_STRESS_ROWS"))
	if n == 0 {
		n = 1000000
	}
	count, _ := strconv.Atoi(os.Getenv("VOA_STRESS_MEASURE"))
	if count == 0 {
		count = 200
	}
	x := newOwnProjection(n, 12345600)
	i := 0
	frame := func() {
		i++
		packedStep(x, stressAction{"jump", (1234567 + i*1720200) % (n*64 - 2000)})
		if _, e = direct.Render(stressWidth, stressHeight, func(f *ownraster.Surface, force bool) ([]image.Rectangle, error) { return r.draw(f, x, force) }); e != nil {
			panic(e)
		}
	}
	for range 20 {
		frame()
	}
	platform.BeginOwnNativeProbe()
	platform.OwnNativeProbePositiveControl()
	control := platform.EndOwnNativeProbe()
	if control.Mallocs < 1 || control.Callocs < 1 || control.Reallocs < 1 || control.Frees < 2 {
		t.Fatalf("probe positive control failed: %+v", control)
	}
	t.Logf("native probe positive control: %+v", control)
	platform.BeginOwnNativeProbe()
	for range count {
		frame()
	}
	c := platform.EndOwnNativeProbe()
	t.Logf("native render-thread allocator calls for %d warmed jumps: %+v; allocations/frame=%.3f", count, c, float64(c.Mallocs+c.Callocs+c.Reallocs+c.Aligned)/float64(count))
}
