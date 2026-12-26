//go:build !android && (linux || (windows && amd64))

package app

import (
	"context"
	"fmt"
	"time"

	engine "github.com/Maxiviper117/voa/internal/render"
	transport "github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/ui"
)

// Interaction describes a native action, a visible label barrier or a capture.
type Interaction struct {
	Click, Text, WaitFor, Capture string
	Key                           int
	X, Y, ScrollY                 float64 // wheel input; logical pointer coordinates and delta
}

// Report separates capture-free draws from injection-to-acknowledged-frame intervals.
type Report struct {
	Render, Input []time.Duration
	Revision      uint64
}

type playback struct {
	receipt <-chan transport.Delivery
	steps   []Interaction
	report  Report
	waiting uint64
	started time.Time
}

// Play uses the real event queue and presentation loop. Pass a context with
// a deadline to bound waits for application-specific asynchronous responses.
func Play[M, Msg any](ctx context.Context, p Program[M, Msg], steps ...Interaction) (Report, error) {
	test := &playback{steps: steps}
	err := run(ctx, p, test)
	if err == nil && (len(test.steps) > 0 || test.receipt != nil || test.waiting != 0) {
		err = fmt.Errorf("window closed before completing playback")
	}
	return test.report, err
}

func (t *playback) advance(r *engine.Renderer, in *transport.Queue, controls bool) (bool, error) {
	rev := r.Displayed.Revision
	if rev < t.report.Revision {
		return false, fmt.Errorf("presentation regressed")
	}
	t.report.Revision = rev
	if t.receipt != nil {
		select {
		case ack := <-t.receipt:
			if ack.Err != nil {
				return false, ack.Err
			}
			t.receipt = nil
			t.waiting = ack.Revision
		default:
			return false, nil
		}
	}
	if t.waiting != 0 {
		if rev < t.waiting {
			return false, nil
		}
		t.report.Input = append(t.report.Input, time.Since(t.started))
		t.waiting = 0
	}
	if r.Engine.Active() || rev == 0 {
		return false, nil
	}
	if len(t.steps) == 0 {
		return true, nil
	}
	step := t.steps[0]
	if step.WaitFor != "" {
		found := false
		for _, n := range r.Tree.Nodes {
			if n.Label == step.WaitFor {
				found = true
				break
			}
		}
		if !found {
			return false, nil
		}
	}
	if step.Capture != "" {
		st, err := r.Present(step.Capture)
		if err != nil {
			return false, err
		}
		if st.Deferred {
			return false, nil
		}
	}
	if step.Click != "" || step.Text != "" || step.Key != 0 || step.ScrollY != 0 {
		n := ui.NativeInput{Kind: 4, Text: step.Text}
		if step.Key != 0 {
			n = ui.NativeInput{Kind: 5, Key: step.Key}
		}
		if step.Click != "" {
			x, y, ok := r.Displayed.Point(0, step.Click)
			if !ok {
				return false, fmt.Errorf("missing action %q", step.Click)
			}
			n = ui.NativeInput{Kind: 2, X: x, Y: y}
		}
		var event transport.Event
		t.started = time.Now()
		if controls {
			input := ui.ControlInput{Kind: n.Kind, X: n.X, Y: n.Y, Text: n.Text, Key: n.Key}
			if step.ScrollY != 0 {
				input = ui.ControlInput{Kind: 10, X: step.X, Y: step.Y, ScrollY: step.ScrollY}
			}
			actual, err := r.Window.InjectControl(input)
			if err != nil {
				return false, err
			}
			event = controlEvent(r, actual)
		} else {
			if step.ScrollY != 0 {
				return false, fmt.Errorf("scroll playback requires controls")
			}
			actual, err := r.Window.InjectInput(n)
			if err != nil {
				return false, err
			}
			var ok bool
			event, ok = r.Displayed.Event(actual)
			if !ok || step.Click != "" && event.Kind != step.Click {
				return false, fmt.Errorf("input %q missed", step.Click)
			}
		}
		if t.receipt = in.OfferTracked(event); t.receipt == nil {
			return false, fmt.Errorf("input blocked")
		}
	}
	t.steps = t.steps[1:]
	return false, nil
}

func (t *playback) active() bool                 { return t.receipt != nil || t.waiting != 0 }
func (t *playback) recordRender(d time.Duration) { t.report.Render = append(t.report.Render, d) }
