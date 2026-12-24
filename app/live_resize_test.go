package app

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/platform"
	engine "github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/motion"
	"github.com/Maxiviper117/voa/ui"
)

// This fixture deliberately holds the run loop in one probe while native
// expose watches perform frames. It does not use the ordinary SDL poll
// loop between resize steps. A real Windows drag acceptance is separate.
func TestLiveResizeFramesWhilePumpBlocked(t *testing.T) {
	mode := os.Getenv("VOA_ACTOR_NATIVE")
	if mode == "" {
		t.Skip("requires native SDL")
	}
	p := fixture()
	p.Window.Renderer = map[string]ui.Renderer{"cpu": ui.CPU, "gpu": ui.GPU, "auto": ui.Auto}[mode]
	p.View = func(v *View[string], _ sample) *ui.Node {
		return ui.Box("bg-white", v.Row("moving", ui.Text("Live resize and motion", "h-10 text-lg")))
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	tested := false
	err := runLoop(ctx, p, nil, 4, func(r *engine.Renderer, _ bool, presented bool) error {
		if !presented || r.Displayed.Revision == 0 || tested {
			return nil
		}
		tested = true
		r.Layer("moving").X.To(100, motion.DefaultSpring)
		positions := map[float64]bool{}
		start := time.Now()
		for i := 0; i < 20; i++ {
			width, height := 400+i*9, 300+i*7
			platform.ResizeFixture(r.Window, width, height)
			time.Sleep(25 * time.Millisecond)
			if !platform.LiveExposeFixture(r.Window) {
				return fmt.Errorf("expose %d failed", i)
			}
			if r.Window.Width != width || r.Window.Height != height || r.Tree.Root.Bounds.W != float64(width) || r.Tree.Root.Bounds.H != float64(height) {
				return fmt.Errorf("no live frame for %dx%d, retained %dx%d", width, height, r.Window.Width, r.Window.Height)
			}
			positions[r.Layer("moving").X.Value()] = true
		}
		if len(positions) < 8 {
			return fmt.Errorf("animation stalled during live resizing: %d samples", len(positions))
		}
		t.Logf("20 resized frames before returning to outer pump; %d distinct motion samples, elapsed %s", len(positions), time.Since(start))
		if !platform.QueueQuit() {
			return fmt.Errorf("quit")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !tested {
		t.Fatal("live resize test never ran")
	}
}
