//go:build pixman && linux && !sdl3gpu

package platform

import (
	"math"
	"os"
	"strings"
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
)

func TestPixmanRejectsRotatedAtlasQuad(t *testing.T) {
	if os.Getenv("VOA_TEST_RENDERER") == "" {
		t.Skip("set VOA_TEST_RENDERER for native regression")
	}
	w, err := OpenBackend("Pixman regression", 400, 300, true)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	a, err := NewAtlasRenderer(w)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	label := scene.Text("Pixman", "text-xl")
	root := scene.Box("bg-white", label)
	if _, err = a.PrepareMotionScene(root); err != nil {
		t.Fatal(err)
	}
	if _, err = a.MotionFrame([]LayerPose{{Node: label, Scale: 1, Opacity: 1, Angle: math.Pi / 4}}, ""); err == nil || !strings.Contains(err.Error(), "rotated text") {
		t.Fatalf("rotated atlas quad: %v", err)
	}
}
