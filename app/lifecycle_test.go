package app

import (
	"context"
	"fmt"
	"github.com/Maxiviper117/voa/internal/platform"
	engine "github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/motion"
	"github.com/Maxiviper117/voa/ui"
	"os"
	"testing"
	"time"
)

func TestRunLoopUnderBackpressure(t *testing.T) {
	mode := os.Getenv("VOA_ACTOR_NATIVE")
	if mode == "" {
		t.Skip("requires native SDL")
	}
	for _, scenario := range []string{"quit", "close", "resize"} {
		quit := scenario != "resize"
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			blocked, release := make(chan struct{}), make(chan struct{})
			serviceStopped := make(chan struct{})
			p := fixture()
			p.Window.Renderer = map[string]ui.Renderer{"cpu": ui.CPU, "gpu": ui.GPU, "auto": ui.Auto}[mode]
			p.Init = []Command{{Kind: "watch", Key: "watch"}}
			p.Service = func(ctx context.Context, _ Request) string { <-ctx.Done(); close(serviceStopped); return "ignored" }
			var order []string
			p.Feature = Reduce[sample, string, None](func(m sample, msg string) transition {
				if msg == "left" {
					close(blocked)
					select {
					case <-release:
					case <-serviceStopped:
					case <-ctx.Done():
					}
				}
				order = append(order, msg)
				return Next[sample, string, None](m)
			})
			p.View = func(v *View[string], m sample) *ui.Node {
				v.Focus(ui.KeyRef{ID: 1}, 1, func(text string, back bool) string {
					if back {
						return "erase"
					}
					return text
				})
				v.Navigation("tab", "left", "right")
				return ui.Box("", v.Row("moving", ui.Text("moving", "h-10")))
			}
			stage := 0
			positions := map[float64]bool{}
			err := runLoop(ctx, p, nil, 1, func(r *engine.Renderer, pending, presented bool) error {
				if r.Displayed.Revision == 0 {
					return nil
				}
				switch stage {
				case 0:
					if !platform.QueueKey(r.Window, 1073741904) {
						return fmt.Errorf("failed to post gate")
					}
					stage++
				case 1:
					select {
					case <-blocked:
					default:
						return nil
					}
					if !platform.QueueFixtureText(r.Window) {
						return fmt.Errorf("text injection")
					}
					for _, key := range []int{8, 1073741903, 9} {
						if !platform.QueueKey(r.Window, key) {
							return fmt.Errorf("failed to post key")
						}
					}
					stage++
				case 2:
					if !pending {
						return nil
					}
					if quit {
						if scenario == "close" && !platform.QueueWindowClose(r.Window) || scenario == "quit" && !platform.QueueQuit() {
							return fmt.Errorf("quit injection")
						}
						stage = 6
						return nil
					}
					platform.ResizeFixture(r.Window, 440, 320)
					if !platform.QueueExpose(r.Window) {
						return fmt.Errorf("expose injection")
					}
					stage++
				case 3:
					// Redraw may wait for the next paced slot.
					if !presented {
						return nil
					}
					if !pending || r.Displayed.Revision != 1 {
						return fmt.Errorf("expose did not redraw stalled frame")
					}
					if r.Window.Width != 440 || r.Window.Height != 320 {
						return fmt.Errorf("stalled drawable %dx%d", r.Window.Width, r.Window.Height)
					}
					r.Layer("moving").X.To(60, motion.DefaultSpring)
					stage++
				case 4:
					if !pending || r.Displayed.Revision != 1 {
						return fmt.Errorf("input escaped stall")
					}
					if presented {
						positions[r.Layer("moving").X.Value()] = true
					}
					if len(positions) >= 6 {
						close(release)
						stage++
					}
				case 5:
					if r.Displayed.Revision == 6 {
						if !platform.QueueQuit() {
							return fmt.Errorf("final quit")
						}
						stage++
					}
				}
				return nil
			})
			if err != nil || stage != 6 {
				t.Fatalf("stage %d: %v", stage, err)
			}
			if quit {
				if len(order) != 1 {
					t.Fatal("delivery after quit", order)
				}
			} else if fmt.Sprint(order) != "[left abc erase right tab]" {
				t.Fatal(order)
			}
			t.Log(mode, order, len(positions))
		})
	}
}
