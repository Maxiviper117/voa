//go:build !android && (linux || (windows && amd64))

package platform

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
)

func TestProductionOwnCPUCompleteScene(t *testing.T) {
	if os.Getenv("SDL_VIDEODRIVER") == "" {
		t.Setenv("SDL_VIDEODRIVER", "dummy")
	}
	w, a, e := openDefaultTestRenderer(t, "Voa CPU complete scene", 400, 300, CPU)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	defer a.Close()
	if !a.OwnCPU() || a.blend.enabled() || w.accelerated {
		t.Fatal("CPU did not select independent rasterizer")
	}
	text := scene.Text("AB", "text-lg")
	text.Absolute = &Rect{X: 18, Y: 80, W: 80, H: 32}
	icon := scene.MakeNode("icon", "lucide/zap", "text-white")
	icon.Absolute = &Rect{X: 24, Y: 24, W: 20, H: 20}
	card := scene.Box("bg-indigo-600 rounded-lg", icon)
	card.Absolute = &Rect{X: 16, Y: 16, W: 40, H: 40}
	frame := scene.Box("bg-white", card, text)
	dir := t.TempDir()
	first, e := a.Frame(frame, true, filepath.Join(dir, "first.png"))
	if e != nil {
		t.Fatal(e)
	}
	if first.UploadBytes != 0 || first.CPUAtlasBytes <= 0 || first.NewGlyphs == 0 || first.NewIcons == 0 || first.PresentationBytes != 400*300*4 {
		t.Fatalf("unexpected first frame: %+v", first)
	}
	original := append([]uint32(nil), a.own.Canvas().Surface.Pixels...)
	iconLight := 0
	for y := 24; y < 44; y++ {
		for x := 24; x < 44; x++ {
			p := original[y*400+x]
			if p>>16&255 > 220 && p>>8&255 > 220 {
				iconLight++
			}
		}
	}
	if iconLight < 8 {
		t.Fatal("SVG icon did not render")
	}
	if st, e := a.Frame(frame, false, ""); e != nil || st.GeometryCalls != 0 || st.PresentationBytes != 0 {
		t.Fatalf("unchanged frame not skipped: %+v %v", st, e)
	}
	// Similar-sized labels can share the same quad bounds but not the same
	// immutable masks; equality must account for the mask reference.
	text.Label = "CD"
	st, e := a.Frame(frame, false, "")
	if e != nil {
		t.Fatal(e)
	}
	if slices.Equal(original, a.own.Canvas().Surface.Pixels) || st.PresentationBytes == 0 || st.PresentationBytes >= 400*300*4 || st.UploadBytes != 0 {
		t.Fatalf("text edit failed or repainted entire frame: %+v", st)
	}
	if e = a.ValidateAtlas(); e != nil {
		t.Fatal(e)
	}
	if _, e = a.PrepareMotionScene(frame); e != nil {
		t.Fatal(e)
	}
	p := LayerPose{Node: card, X: 40.5, Y: 15.25, Angle: .3, Scale: 1.1, Opacity: .65}
	if _, e = a.MotionFrame([]LayerPose{p}, filepath.Join(dir, "motion.png")); e != nil {
		t.Fatal(e)
	}
	// Eviction while a prepared scene is retained must not invalidate masks.
	oldRefs := a.own.References()
	a.own.maskBytes = cpuMaskBudget
	run, e := a.shape(fontKey{size: 23}, "Ω")
	if e != nil || len(run.glyphs) == 0 {
		t.Fatalf("shape: %v", e)
	}
	key, _, _ := glyphPosition(fontKey{size: 23}, run.glyphs[0], 0, 0)
	if _, e = a.get(key); e != nil {
		t.Fatal(e)
	}
	if !slices.Equal(oldRefs, a.own.References()) {
		t.Fatal("cache eviction mutated prepared mask references")
	}
	p.X++
	if _, e = a.MotionFrame([]LayerPose{p}, filepath.Join(dir, "retained-after-eviction.png")); e != nil {
		t.Fatal(e)
	}
	if e = a.RecreateDrawable(420, 320); e != nil {
		t.Fatal(e)
	}
	if !a.OwnCPU() {
		t.Fatal("resize switched away from own CPU")
	}
	if _, e = a.Frame(frame, true, filepath.Join(dir, "resized.png")); e != nil {
		t.Fatal(e)
	}
	if a.own.Canvas().Surface.W != 420 || a.own.Canvas().Surface.H != 320 {
		t.Fatal("own framebuffer size did not follow resize")
	}
}

func TestProductionOwnCPUAutoFallback(t *testing.T) {
	t.Setenv("SDL_GPU_DRIVER", "voa-unavailable")
	if os.Getenv("SDL_VIDEODRIVER") == "" {
		t.Setenv("SDL_VIDEODRIVER", "dummy")
	}
	w, a, e := openDefaultTestRenderer(t, "Auto fallback", 340, 260, Auto)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	defer a.Close()
	if !a.OwnCPU() {
		t.Fatal("Auto software fallback is not Voa CPU")
	}
}
