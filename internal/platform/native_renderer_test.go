//go:build linux || (windows && amd64)

package platform

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/scene"
)

func TestVertexChannelsAndMotionOpacity(t *testing.T) {
	a := AtlasRenderer{}
	a.fill(Rect{W: 20, H: 20}, 0, 0xe84017)
	applyPose(a.solid, vertexSpan{end: len(a.solid)}, LayerPose{Node: &Node{}, Scale: 1, Opacity: .5})
	c := a.solid[0].color
	maxChannel := float64(channel(255))
	for i, v := range []float64{float64(c.r), float64(c.g), float64(c.b), float64(c.a)} {
		want := []float64{232, 64, 23, 128}[i]
		if math.Abs(v*255/maxChannel-want) > .01 {
			t.Fatalf("channel %d = %v, want %v", i, v, want)
		}
	}
}

// Exercise the real window, texture, input and readback paths on a graphics host.
func TestNativeRenderer(t *testing.T) {
	backend := os.Getenv("VOA_TEST_RENDERER")
	if backend == "" {
		t.Skip("set VOA_TEST_RENDERER to sdl2 or sdl3gpu on a graphics host")
	}
	w, err := OpenBackend("Voa renderer regression", 400, 300, true)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	name, driver := w.Backend()
	t.Log(name, driver)
	switch backend {
	case "sdl3gpu":
		if name != "gpu" || driver == "" || driver == "software" {
			t.Fatalf("expected an SDL3 GPU device, got %s/%s", name, driver)
		}
	case "sdl2":
		if name == "gpu" {
			t.Fatal("SDL2 baseline unexpectedly used GPU renderer")
		}
	default:
		t.Fatalf("unknown renderer %q", backend)
	}
	atlas, err := NewAtlasRenderer(w)
	if err != nil {
		t.Fatal(err)
	}
	defer atlas.Close()
	tile := scene.Box("size-16")
	tile.Style.BG = 0xe84017
	label := scene.Text("Atlas", "text-xl text-zinc-950")
	root := scene.Box("bg-white", tile, label)
	prep, err := atlas.PrepareMotionScene(root)
	if err != nil || prep.UploadBytes == 0 {
		t.Fatalf("prepare %+v: %v", prep, err)
	}
	path := filepath.Join(t.TempDir(), "frame.png")
	stats, err := atlas.MotionFrame([]LayerPose{{Node: tile, X: 100, Scale: 1, Opacity: 1}}, path)
	if err != nil || stats.UploadBytes != 0 {
		t.Fatalf("motion frame %+v: %v", stats, err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	img, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	for x, want := range map[int]color.RGBA{10: {255, 255, 255, 255}, 110: {232, 64, 23, 255}} {
		if got := color.RGBAModel.Convert(img.At(x, 10)); got != want {
			t.Errorf("pixel %d,10 = %v, want %v", x, got, want)
		}
	}
	ink := 0
	for y := 64; y < 120; y++ {
		for x := 0; x < 120; x++ {
			r, _, _, _ := img.At(x, y).RGBA()
			if r < 0x8000 {
				ink++
			}
		}
	}
	if ink < 10 {
		t.Fatalf("glyph texture missing: %d dark pixels", ink)
	}
	// Move the glyphs too and sample inside a rotated corner, outside the
	// unrotated half-size square. Repeating with a new pose must reuse geometry.
	poses := []LayerPose{{Node: tile, X: 100, Y: 15, Angle: math.Pi / 4, Scale: .5, Opacity: .5}, {Node: label, X: 150, Scale: 1, Opacity: 1}}
	check := func(name string) image.Image {
		t.Helper()
		out := filepath.Join(filepath.Dir(path), name+".png")
		if _, err := atlas.MotionFrame(poses, out); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(out)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		im, err := png.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		return im
	}
	rotated := check("rotated")
	r, g, b, _ := rotated.At(151, 47).RGBA()
	if math.Abs(float64(r>>8)-244) > 2 || math.Abs(float64(g>>8)-159) > 2 || math.Abs(float64(b>>8)-139) > 2 {
		t.Fatalf("rotated translucent corner = %v", rotated.At(151, 47))
	}
	moved := 0
	for y := 64; y < 120; y++ {
		for x := 0; x < 120; x++ {
			r, _, _, _ := rotated.At(x+150, y).RGBA()
			if r < 0x8000 {
				moved++
			}
		}
	}
	if moved != ink {
		t.Fatalf("translated glyph pixels = %d, want %d", moved, ink)
	}
	poses[0].Opacity = 0
	if got := color.RGBAModel.Convert(check("hidden").At(132, 47)); got != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("opacity update = %v", got)
	}
	if backend == "sdl3gpu" && (len(atlas.motionSolid) != 0 || len(atlas.motionText) != 0) {
		t.Fatal("GPU pass copied CPU vertices")
	}
	tile.Style.BG = 0x00ff00
	if _, err := atlas.PrepareMotionScene(root); err != nil {
		t.Fatal(err)
	}
	poses[0].Opacity = 1
	if got := color.RGBAModel.Convert(check("rebuilt").At(132, 47)); got != (color.RGBA{0, 255, 0, 255}) {
		t.Fatalf("stale geometry = %v", got)
	}
	// Drain both events together. Velocity depends on when each event was queued.
	start := time.Now()
	if err := w.queuePointer(2, 37, 21); err != nil {
		t.Fatal(err)
	}
	time.Sleep(25 * time.Millisecond)
	if err := w.queuePointer(4, 57, 21); err != nil {
		t.Fatal(err)
	}
	var down uint32
	pressed, released := false, false
	for !released && time.Since(start) < time.Second {
		kind, x, y, stamp := w.TimedPointerEvent(50)
		if kind == 2 && x == 37 && y == 21 {
			down, pressed = stamp, true
		}
		if kind == 4 && x == 57 && y == 21 {
			delta := time.Duration(stamp-down) * time.Millisecond
			if !pressed || delta < 10*time.Millisecond || delta > time.Since(start)+20*time.Millisecond {
				t.Fatalf("invalid pointer timestamps: down=%d up=%d", down, stamp)
			}
			released = true
		}
	}
	if !released {
		t.Fatal("missing pointer release")
	}
	if err := w.queuePointer(3, 12, 34); err != nil {
		t.Fatal(err)
	}
	if err := w.InjectPointer(3, 80.5, 41.5, func(_ int, x, y float64) {
		if x != 80 || y != 41 {
			t.Errorf("stray motion replaced scripted sample at %v,%v", x, y)
		}
	}); err != nil {
		t.Fatal(err)
	}
	for _, e := range []ControlInput{{Kind: 7, X: 37, Y: 21}, {Kind: 2, X: 37, Y: 21}, {Kind: 5, Key: 9, Shift: true, Repeat: true}, {Kind: 4, Text: "Voa"}} {
		got, err := w.InjectControl(e)
		if err != nil || got != e {
			t.Fatalf("injected %+v, got %+v: %v", e, got, err)
		}
	}
}
