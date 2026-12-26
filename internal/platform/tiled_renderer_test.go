//go:build !android && (linux || (windows && amd64))

package platform

import (
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
)

func TestTiledDamageAndResize(t *testing.T) {
	if os.Getenv("VOA_TEST_RENDERER") != "blend2d" {
		t.Skip("set VOA_TEST_RENDERER=blend2d with both build tags")
	}
	w, err := OpenBackend("tile damage", 400, 300, false)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	a, err := NewAtlasRenderer(w)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err = a.UseTiledBlend2D(2, true); err != nil {
		t.Fatal(err)
	}
	back := scene.Box("")
	back.Style.BG = 0xe84017
	back.Absolute = &scene.Rect{X: 20, Y: 20, W: 100, H: 100}
	front := scene.Box("rounded-xl")
	front.Style.BG = 0x2244dd
	front.Absolute = &scene.Rect{X: 70, Y: 40, W: 90, H: 80}
	text := scene.Text("Rotated", "text-xl text-zinc-950")
	text.Absolute = &scene.Rect{X: 220, Y: 30, W: 100, H: 40}
	root := scene.Box("bg-white", back, front, text)
	if _, err = a.PrepareMotionScene(root); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "frame.png")
	poses := []LayerPose{{Node: back, Scale: 1, Opacity: 1}, {Node: front, Scale: 1, Opacity: 1}, {Node: text, Scale: 1, Opacity: 1}}
	draw := func() AtlasStats {
		t.Helper()
		st, err := a.MotionFrame(poses, path)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	pixel := func(x, y int) color.RGBA {
		t.Helper()
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		im, err := png.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		return color.RGBAModel.Convert(im.At(x, y)).(color.RGBA)
	}
	draw()
	if st := draw(); st.DirtyPixels != 0 || st.PresentationBytes != 0 {
		t.Fatalf("unchanged frame: %+v", st)
	}
	// Disjoint damage at opposite sides, including geometry outside the viewport,
	// exercises bin boundaries and a shared haloed scratch replay.
	poses[0].X, poses[2].X, poses[2].Angle = -35, 70, .1
	draw()
	poses[0].X, poses[2].X, poses[2].Angle = 0, 0, 0
	draw()
	poses[0], poses[1] = poses[1], poses[0]
	draw()
	if got := pixel(80, 60); got != (color.RGBA{232, 64, 23, 255}) {
		t.Fatalf("z-order change not repainted: %v", got)
	}
	poses[0], poses[1] = poses[1], poses[0]
	poses[0].X = 160
	if st := draw(); st.DirtyPixels == 0 || st.DirtyPixels >= 400*300 {
		t.Fatalf("move damage: %+v", st)
	}
	if got := pixel(30, 30); got != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("old position not cleared: %v", got)
	}
	if got := pixel(80, 60); got != (color.RGBA{34, 68, 221, 255}) {
		t.Fatalf("occluder not repainted: %v", got)
	}
	poses[1].Opacity = .5
	poses[2].Angle, poses[2].Opacity = math.Pi/6, .5
	draw() // full-repaint oracle also checks fractional coverage and rotated text.
	root.Children = []*scene.Node{front, text}
	if _, err = a.PrepareMotionScene(root); err != nil {
		t.Fatal(err)
	}
	poses = poses[1:]
	draw()
	if got := pixel(190, 30); got != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("deleted node left pixels: %v", got)
	}
	text.Label = "New glyph Ω"
	if _, err = a.PrepareMotionScene(root); err != nil {
		t.Fatal(err)
	}
	if st := draw(); st.DirtyPixels != 400*300 {
		t.Fatalf("atlas change did not invalidate: %+v", st)
	}
	if err = a.RecreateDrawable(420, 320); err != nil {
		t.Fatal(err)
	}
	if !a.blend.tiled() || !a.blend.verifyTiles() {
		t.Fatal("resize lost tile mode")
	}
	if _, err = a.PrepareMotionScene(root); err != nil {
		t.Fatal(err)
	}
	if st := draw(); st.DirtyPixels != 420*320 {
		t.Fatalf("resize did not repaint all pixels: %+v", st)
	}
}

func TestDirectOpaqueRectangle(t *testing.T) {
	if os.Getenv("VOA_TEST_RENDERER") != "blend2d" || os.Getenv("VOA_TILE_DIRECT") != "1" {
		t.Skip("requires Blend2D and enabled direct fills")
	}
	w, err := OpenBackend("direct rectangle", 400, 300, false)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	a, err := NewAtlasRenderer(w)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err = a.UseTiledBlend2D(1, true); err != nil {
		t.Fatal(err)
	}
	rect := scene.Box("")
	rect.Style.BG = 0xe84017
	rect.Absolute = &scene.Rect{X: 70, Y: 40, W: 90, H: 80}
	root := scene.Box("bg-white", rect)
	if _, err = a.PrepareMotionScene(root); err != nil {
		t.Fatal(err)
	}
	pose := []LayerPose{{Node: rect, Scale: 1, Opacity: 1}}
	st, err := a.MotionFrame(pose, "")
	if err != nil || st.DirectRects == 0 {
		t.Fatalf("direct fill not exercised: %+v, %v", st, err)
	}
	pose[0].X = 65
	st, err = a.MotionFrame(pose, "")
	if err != nil || st.DirectRects == 0 {
		t.Fatalf("moved direct fill: %+v, %v", st, err)
	}
	second := scene.Box("")
	second.Style.BG = 0x2244dd
	second.Absolute = &scene.Rect{X: 100, Y: 55, W: 90, H: 80}
	root.Children = append(root.Children, second)
	if _, err = a.PrepareMotionScene(root); err != nil {
		t.Fatal(err)
	}
	st, err = a.MotionFrame([]LayerPose{{Node: rect, Scale: 1, Opacity: 1}, {Node: second, Scale: 1, Opacity: 1}}, "")
	if err != nil || st.DirectRects < 2 {
		t.Fatalf("overlapping direct fills: %+v, %v", st, err)
	}
	root.Children = root.Children[:1]
	if _, err = a.PrepareMotionScene(root); err != nil {
		t.Fatal(err)
	}
	pose[0].Opacity = .5
	st, err = a.MotionFrame(pose, "")
	if err != nil || st.DirectRects != 0 {
		t.Fatalf("translucent rectangle must use fallback: %+v, %v", st, err)
	}
}

func TestTiledFullRepaintFallback(t *testing.T) {
	if os.Getenv("VOA_TEST_RENDERER") != "blend2d" || os.Getenv("VOA_TILE_FULL_THRESHOLD") != "" {
		t.Skip("requires Blend2D with default threshold")
	}
	w, err := OpenBackend("full repaint fallback", 400, 300, false)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	a, err := NewAtlasRenderer(w)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err = a.UseTiledBlend2D(1, true); err != nil {
		t.Fatal(err)
	}
	r := scene.Box("")
	r.Style.BG = 0xe84017
	r.Absolute = &scene.Rect{X: 0, Y: 0, W: 400, H: 300}
	root := scene.Box("bg-white", r)
	if _, err = a.PrepareMotionScene(root); err != nil {
		t.Fatal(err)
	}
	pose := []LayerPose{{Node: r, Scale: 1, Opacity: 1}}
	if _, err = a.MotionFrame(pose, ""); err != nil {
		t.Fatal(err)
	}
	pose[0].X = 1
	st, err := a.MotionFrame(pose, "")
	if err != nil || st.FullRepaint != 1 {
		t.Fatalf("fallback: %+v, %v", st, err)
	}
}
