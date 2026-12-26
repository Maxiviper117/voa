//go:build !android && (linux || (windows && amd64))

package platform

import (
	"github.com/Maxiviper117/voa/internal/scene"
	"os"
	"slices"
	"testing"
)

func openDefaultTestRenderer(t *testing.T, title string, width, height int, policy Renderer) (*Window, *AtlasRenderer, error) {
	t.Helper()
	if !legacySDL && os.Getenv("VOA_WINDOW_HOST") == "" && policy != GPU {
		return OpenCPUFixture(width, height)
	}
	return OpenRenderer(title, width, height, policy)
}

func TestExplicitCPUFixture(t *testing.T) {
	if w, a, err := OpenCPUFixture(0, 10); err == nil || w != nil || a != nil {
		t.Fatal("invalid fixture accepted")
	}
	w, a, err := OpenCPUFixture(160, 100)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	defer a.Close()
	target, ok := w.cpuPresent.target.(*fixtureCPUSurface)
	if !ok || !a.OwnCPU() || legacyTestResources(w, a) {
		t.Fatal("unexpected fixture backend")
	}
	root := scene.Box("bg-white", scene.Text("Native CPU", "text-lg"))
	if st, err := a.Frame(root, true, ""); err != nil || st.PresentationBytes != 160*100*4 {
		t.Fatalf("initial frame: %+v %v", st, err)
	}
	if !slices.Equal(target.frame.Pixels, a.own.Canvas().Surface.Pixels) {
		t.Fatal("fixture differs from raster")
	}
	ResizeFixture(w, 220, 130)
	if st, err := a.Frame(root, true, ""); err != nil || st.PresentationBytes != 220*130*4 {
		t.Fatalf("resized frame: %+v %v", st, err)
	}
	if !slices.Equal(target.frame.Pixels, a.own.Canvas().Surface.Pixels) {
		t.Fatal("resized fixture differs from raster")
	}
	if st, err := a.Frame(root, false, ""); err != nil || st.PresentationBytes != 0 {
		t.Fatalf("idle frame: %+v %v", st, err)
	}
}
