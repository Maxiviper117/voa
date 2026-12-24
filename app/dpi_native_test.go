package app

import (
	"context"
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/platform"
	engine "github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/ui"
)

func TestNativeAppDPITransitionInputAndCommit(t *testing.T) {
	if os.Getenv("VOA_DPI_NATIVE") == "" {
		t.Skip("requires native SDL fixture")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	p := fixture()
	p.Window.Renderer = ui.Auto
	p.Controls = func(c *Controls[sample, string]) *ui.FocusScope {
		b := ui.ActionButton(c.Scope, "Save", func() { c.Send("saved") }, ui.ControlOptions{})
		return ui.NewFocusScope(ui.Box("p-4", b.Root), b)
	}
	scales := []float64{1.25, 1.5, 2, 1}
	stage, index := 0, 0
	var targetRevision uint64
	var x0, y0 float64
	err := runLoop(ctx, p, nil, 1, func(r *engine.Renderer, _ bool, presented bool) error {
		if r.Displayed.Revision == 0 {
			return nil
		}
		if stage == 0 {
			x, y, ok := r.Displayed.Point(0, "Save")
			if !ok {
				return fmt.Errorf("missing initial Save target")
			}
			x0, y0 = x, y
			targetRevision = r.Displayed.Revision
			if err := r.Window.SetDisplayScaleFixture(scales[index]); err != nil {
				return err
			}
			stage = 1
		} else if stage == 1 && presented && r.Window.Metrics().Scale == scales[index] {
			if r.Displayed.Revision != targetRevision {
				return fmt.Errorf("DPI fabricated actor revision")
			}
			x, y, ok := r.Displayed.Point(0, "Save")
			if !ok || math.Abs(x-x0) > 2 || math.Abs(y-y0) > 2 {
				return fmt.Errorf("logical target drift %v,%v -> %v,%v", x0, y0, x, y)
			}
			if !platform.QueueLogicalClickFixture(r.Window, x, y) {
				return fmt.Errorf("click enqueue")
			}
			stage = 2
		} else if stage == 2 && presented && r.Displayed.Revision == targetRevision+1 {
			if m := r.Window.Metrics(); m.Scale != scales[index] || m.PixelWidth != int(400*scales[index]) || m.PixelHeight != int(300*scales[index]) {
				return fmt.Errorf("model commit reset physical DPI size %+v", m)
			}
			t.Logf("scale %.2f input delivered and committed revision %d", scales[index], r.Displayed.Revision)
			index++
			if index == len(scales) {
				stage = 3
				if !platform.QueueQuit() {
					return fmt.Errorf("quit")
				}
				return nil
			}
			targetRevision = r.Displayed.Revision
			if err := r.Window.SetDisplayScaleFixture(scales[index]); err != nil {
				return err
			}
			stage = 1
		}
		return nil
	})
	if err != nil || stage != 3 {
		t.Fatal(stage, index, err)
	}
}
