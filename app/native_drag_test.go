package app

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/platform"
	engine "github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/ui"
)

// TestNativeDragBurst measures the production loop from SDL enqueue to
// presentation of a marker after a reversal, release and keyboard step.
func TestNativeDragBurst(t *testing.T) {
	mode := os.Getenv("VOA_ACTOR_NATIVE")
	if mode == "" {
		t.Skip("set VOA_ACTOR_NATIVE")
	}
	p := fixture()
	p.Window = Window{Title: "Drag reversal", Width: 400, Height: 240, Renderer: map[string]ui.Renderer{"cpu": ui.CPU, "gpu": ui.GPU, "auto": ui.Auto}[mode]}
	p.Controls = func(c *Controls[sample, string]) *ui.FocusScope {
		s := c.Scope
		slider := ui.Slider(s, "Position", s.State(50), ui.ControlOptions{})
		done := s.State("waiting")
		marker := ui.ActionButton(s, "Finish", func() { done.Set("done") }, ui.ControlOptions{})
		return ui.NewFocusScope(ui.Box("p-4 gap-4", slider.Root, marker.Root, s.LiveText(done, "text-sm")), slider, marker)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	stop := errors.New("finished")
	var start time.Time
	frames := 0
	err := runLoop(ctx, p, nil, 1, func(r *engine.Renderer, _ bool, presented bool) error {
		if !presented {
			return nil
		}
		nodes := r.Tree.Root.Children
		if start.IsZero() {
			b := nodes[0].Children[0].Bounds
			x, y := b.X+b.W/2, b.Y+b.H/2
			start = time.Now()
			if err := platform.QueuePointerFixture(r.Window, 2, x, y); err != nil {
				return err
			}
			for i := 1; i <= 120; i++ {
				dx := min(i*2, 240-i*4)
				if err := platform.QueuePointerFixture(r.Window, 3, x+float64(dx), y); err != nil {
					return err
				}
			}
			if err := platform.QueuePointerFixture(r.Window, 4, b.X, y); err != nil {
				return err
			}
			button := nodes[1].Bounds
			if !platform.QueueKey(r.Window, 1073741903) || !platform.QueueLogicalClickFixture(r.Window, button.X+10, button.Y+10) {
				return errors.New("queue marker")
			}
			return nil
		}
		frames++
		if nodes[2].Label != "done" {
			return nil
		}
		value := nodes[0].Children[1].Label
		t.Logf("%s 120 moves: %v, %d presentations, final %s", mode, time.Since(start), frames, value)
		if value != "5%" {
			t.Errorf("release and arrow out of order: %s", value)
		}
		if frames > 10 {
			t.Errorf("replayed queued pointer samples across %d frames", frames)
		}
		return stop
	})
	if !errors.Is(err, stop) {
		t.Fatalf("marker not presented: %v (%d frames)", err, frames)
	}
}
