//go:build !android && (linux || (windows && amd64))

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
	applyPose(a.solid, vertexSpan{End: len(a.solid)}, LayerPose{Node: &Node{}, Scale: 1, Opacity: .5})
	c := a.solid[0].Color
	maxChannel := float64(channel(255))
	for i, v := range []float64{float64(c.R), float64(c.G), float64(c.B), float64(c.A)} {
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
		t.Skip("set VOA_TEST_RENDERER to sdl2, sdl3gpu, sdl3software or blend2d")
	}
	w, err := OpenBackend("Voa renderer regression", 400, 300, backend != "sdl3software" && backend != "blend2d")
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	name, driver := w.Backend()
	t.Log(name, driver)
	switch backend {
	case "sdl3software", "blend2d":
		if name != "software" || driver != "software" {
			t.Fatalf("expected software renderer, got %s/%s", name, driver)
		}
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
	if backend == "blend2d" {
		if err := atlas.UseBlend2D(0); err == nil {
			t.Fatal("accepted zero workers")
		}
		if err := atlas.UseBlend2D(1); err != nil {
			t.Fatal(err)
		}
		if err := atlas.UseBlend2D(1); err == nil {
			t.Fatal("accepted a second backend selection")
		}
	}
	tile := scene.Box("size-16")
	tile.Style.BG = 0xe84017
	label := scene.Text("Atlas", "text-xl text-zinc-950")
	root := scene.Box("bg-white", tile, label)
	prep, err := atlas.PrepareMotionScene(root)
	if err != nil || (backend == "blend2d" && (prep.UploadBytes != 0 || prep.CPUAtlasBytes == 0)) || (backend != "blend2d" && prep.UploadBytes == 0) {
		t.Fatalf("prepare %+v: %v", prep, err)
	}
	dir := os.Getenv("VOA_TEST_CAPTURE_DIR")
	if dir == "" {
		dir = t.TempDir()
	} else if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "frame.png")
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
	poses[1].Angle = math.Pi / 6
	poses[1].Opacity = .5
	check("rotated-glyph")
	poses[1].Angle = 0
	poses[1].Opacity = 1
	poses[1].Scale = 0
	if _, err := atlas.MotionFrame(poses, ""); err != nil {
		t.Fatalf("zero-scale glyph: %v", err)
	}
	poses[1].Scale = 1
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

// TestBlend2DClippedContent exercises the actual CPU backend's clipped atlas
// quads, SVG masks and rounded geometry, including after drawable recreation.
func TestBlend2DClippedContent(t *testing.T) {
	if os.Getenv("VOA_TEST_RENDERER") != "blend2d" {
		t.Skip("set VOA_TEST_RENDERER=blend2d with both build tags")
	}
	w, err := OpenBackend("Blend2D clipped content", 400, 300, false)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	a, err := NewAtlasRenderer(w)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.UseBlend2D(2); err != nil {
		t.Fatal(err)
	}
	label := scene.Text("WWWWWWWWWW", "text-xl text-zinc-950")
	label.Absolute = &scene.Rect{X: 20.25, Y: 30, W: 29.5, H: 40}
	icon := scene.MakeNode("icon", "search", "text-zinc-950")
	icon.Absolute = &scene.Rect{X: 100, Y: 30, W: 32, H: 32}
	tile := scene.Box("rounded-xl")
	tile.Style.BG = 0xe84017
	tile.Absolute = &scene.Rect{X: 180, Y: 30, W: 64, H: 64}
	root := scene.Box("bg-white", label, icon, tile)
	path := filepath.Join(t.TempDir(), "content.png")
	st, err := a.Frame(root, true, path)
	if err != nil || st.CPUAtlasBytes == 0 || st.UploadBytes != 0 || st.PresentationBytes != 400*300*4 {
		t.Fatalf("frame %+v: %v", st, err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	ink := func(x0, y0, x1, y1 int) int {
		n := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				if r < 0x8000 && g < 0x8000 && b < 0x8000 {
					n++
				}
			}
		}
		return n
	}
	if n := ink(20, 30, 50, 70); n < 10 {
		t.Fatalf("clipped glyph missing: %d", n)
	}
	if n := ink(50, 30, 90, 70); n != 0 {
		t.Fatalf("glyph escaped its clip: %d", n)
	}
	if n := ink(100, 30, 132, 62); n < 10 {
		t.Fatalf("SVG icon missing: %d", n)
	}
	if got := color.RGBAModel.Convert(img.At(180, 30)); got != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("rounded corner: %v", got)
	}
	if got := color.RGBAModel.Convert(img.At(212, 62)); got != (color.RGBA{232, 64, 23, 255}) {
		t.Fatalf("rounded center: %v", got)
	}
	if err := a.RecreateDrawable(420, 320); err != nil {
		t.Fatal(err)
	}
	if !a.blend.enabled() || a.blend.workers() != 2 {
		t.Fatal("resize lost Blend2D backend")
	}
	if _, err := a.PrepareMotionScene(root); err != nil {
		t.Fatal(err)
	}
	rotatedPath := filepath.Join(t.TempDir(), "rotated-clip.png")
	if _, err := a.MotionFrame([]LayerPose{
		{Node: label, Angle: math.Pi / 6, Scale: 1, Opacity: .5},
		{Node: icon, Angle: math.Pi / 4, Scale: 1, Opacity: .5},
	}, rotatedPath); err != nil {
		t.Fatal(err)
	}
	f, err = os.Open(rotatedPath)
	if err != nil {
		t.Fatal(err)
	}
	rotated, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	// Undo the layer rotation for dark pixels near the label. Allow a two-pixel
	// antialiasing fringe but reject content escaping the transformed clip.
	cx, cy := label.Bounds.X+label.Bounds.W/2, label.Bounds.Y+label.Bounds.H/2
	sn, cs := math.Sincos(math.Pi / 6)
	visible := 0
	for y := 0; y < 110; y++ {
		for x := 0; x < 90; x++ {
			r, g, b, _ := rotated.At(x, y).RGBA()
			if r >= 0xd000 || g >= 0xd000 || b >= 0xd000 {
				continue
			}
			visible++
			dx, dy := float64(x)+.5-cx, float64(y)+.5-cy
			px, py := cx+dx*cs+dy*sn, cy-dx*sn+dy*cs
			if px < label.Bounds.X-2 || px > label.Bounds.X+label.Bounds.W+2 || py < label.Bounds.Y-2 || py > label.Bounds.Y+label.Bounds.H+2 {
				t.Fatalf("rotated glyph escaped clip at %d,%d", x, y)
			}
		}
	}
	if visible < 10 {
		t.Fatalf("rotated translucent glyph missing: %d pixels", visible)
	}
}
