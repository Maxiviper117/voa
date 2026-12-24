package gpuraster

import (
	"slices"
	"testing"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

func TestSoftwareRenderer(t *testing.T) {
	for _, s := range []string{"llvmpipe (LLVM)", "ANGLE SwiftShader", "Microsoft Basic Render Driver", "softpipe"} {
		if !softwareRenderer(s) {
			t.Fatal("missed software renderer", s)
		}
	}
	if softwareRenderer("NVIDIA GeForce RTX 3060") {
		t.Fatal("misidentified named renderer")
	}
}
func TestAutoCanvas(t *testing.T) {
	c, e := OpenAuto(44, 34, 2048, 1)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	ops := []ownraster.CurveDraw{path(ownraster.NonZero, 177, 0xff88e9a1, move(-4.3, 2.4), line(20.3, 4.2), line(31.1, 23.3), line(4.1, 28.2), closePath())}
	got, e := c.Render(ops, bg)
	if e != nil {
		t.Fatal(e)
	}
	if got.Texture != 0 {
		if got.CPU != nil || got.FallbackReason != "" {
			t.Fatal("mixed GPU/CPU frame")
		}
		return
	}
	if got.CPU == nil || got.FallbackReason == "" {
		t.Fatal("fallback not observable")
	}
	ref := ownraster.New(44, 34)
	r, e := ownraster.NewDynamicComposer(44, 34, 16, 1, ownraster.DynamicStaged, ownraster.CoverageBuckets)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	if e = r.RenderCurves(ref, ops, bg, ownraster.Scalar); e != nil {
		t.Fatal(e)
	}
	if !slices.Equal(ref.Pixels, got.CPU.Pixels) {
		t.Fatal("fallback pixels differ")
	}
	t.Log("auto selected CPU:", got.FallbackReason)
}
func TestAutoOverflowRecovery(t *testing.T) {
	g := newGPU(t, 44, 34, 2)
	c := newCanvas(44, 34, 1, g, "")
	defer c.Close()
	ops := []ownraster.CurveDraw{path(ownraster.NonZero, 255, 0xff88e9a1, move(1, 1), line(20, 1), line(20, 23), line(1, 23), closePath())}
	frame, e := c.Render(ops, bg)
	if e != nil || frame.Texture != 0 || frame.CPU == nil || frame.FallbackReason == "" {
		t.Fatalf("failed to fallback on overflow: %+v %v", frame, e)
	}
	if frame.CPU.Pixels[2*44+2] != 0xff88e9a1 {
		t.Fatal("partially rendered fallback")
	}
	if g.Texture() != 0 {
		t.Fatal("failed GPU frame remained valid")
	}
	frame, e = c.Render(nil, bg)
	if e != nil || frame.Texture == 0 || frame.CPU != nil {
		t.Fatal("subsequent GPU render did not recover", e)
	}
}
