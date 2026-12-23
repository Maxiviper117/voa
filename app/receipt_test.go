package app

import (
	"context"
	"os"
	"testing"
	"time"

	engine "github.com/Maxiviper117/voa/internal/render"
	transport "github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/ui"
)

func TestPlaybackRequiresExactReceipt(t *testing.T) {
	q := transport.NewQueue(1)
	receipt := q.OfferTracked(transport.Event{Kind: "click"})
	e := <-q.Events()
	p := playback{receipt: receipt, started: time.Now()}
	r := engine.NewRenderer(nil, nil)
	r.Displayed.Revision = 3
	check := func(want bool) {
		t.Helper()
		done, err := p.advance(r, q, false)
		if err != nil || done != want {
			t.Fatalf("done=%v want=%v err=%v", done, want, err)
		}
	}
	check(false)
	e.Acknowledge(4, nil)
	check(false)
	r.Displayed.Revision = 4
	check(true)
	p.receipt = q.OfferTracked(transport.Event{Kind: "disabled"})
	e = <-q.Events()
	e.Acknowledge(4, nil)
	check(true)
	if len(p.report.Input) != 2 {
		t.Fatal(p.report)
	}
}

func TestNativeDisabledReceipt(t *testing.T) {
	mode := os.Getenv("VOA_ACTOR_NATIVE")
	if mode == "" {
		t.Skip("requires native renderer")
	}
	p := fixture()
	p.Window.Renderer = map[string]ui.Renderer{"cpu": ui.CPU, "gpu": ui.GPU, "auto": ui.Auto}[mode]
	p.History = &History[sample, string]{}
	p.Controls = func(c *Controls[sample, string]) *ui.FocusScope {
		b := ui.ActionButton(c.Scope, "Disabled", func() { c.Send("saved") }, ui.ControlOptions{Disabled: c.Scope.State(true)})
		return ui.NewFocusScope(ui.Box("p-4", b.Root, ui.Text("still here", "")), b)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	report, err := Play(ctx, p, Interaction{Click: "Disabled"}, Interaction{WaitFor: "still here"})
	if err != nil || len(p.History.Entries()) != 0 || report.Revision != 1 || len(report.Input) != 1 {
		t.Fatal(report, err)
	}
}
