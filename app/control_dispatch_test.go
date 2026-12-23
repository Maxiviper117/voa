package app

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/behavior"
	engine "github.com/Maxiviper117/voa/internal/render"
	transport "github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/ui"
)

func controlledSave() Program[sample, string] {
	p := fixture()
	original := p.Feature
	p.Feature = Reduce[sample, string, None](func(m sample, msg string) transition {
		switch msg {
		case "disable":
			m.Saving = true
		case "enable":
			m.Saving = false
		}
		return original.Update(m, msg)
	})
	p.Controls = func(c *Controls[sample, string]) *ui.FocusScope {
		disabled := BindControl(c, func(m sample) bool { return m.Saving }, func(bool) string { return "ignored" })
		b := ui.ActionButton(c.Scope, "Save", func() { c.Send("saved") }, ui.ControlOptions{Disabled: disabled})
		return ui.NewFocusScope(ui.Box("p-4", b.Root), b)
	}
	return p
}

func TestControlCompatibility(t *testing.T) {
	for _, change := range []string{"tick", "disable", "ABA", "remount", "hide", "owner", "focus", "malformed"} {
		t.Run(change, func(t *testing.T) {
			p := controlledSave()
			tree, owner := Tree{}.Mount(Root(), "save")
			p.Scopes = func(sample) Tree { return tree }
			s, err := NewStory(p)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			c := s.a.controls
			c.root.Layout(ui.Rect{W: 400, H: 300})
			b := c.focus.Controls[0].Root.Bounds
			e := transport.Event{Seq: 1, Revision: 1, Control: &scene.ControlFrame{Input: ui.ControlInput{Kind: 2, X: b.X + b.W/2, Y: b.Y + b.H/2}}}
			switch change {
			case "ABA":
				if err = s.Send("disable"); err != nil {
					t.Fatal(err)
				}
				change = "enable"
			case "remount":
				replacement := ui.ActionButton(c.Scope, "Save", func() { c.Send("saved") }, ui.ControlOptions{})
				c.focus.Controls[0] = replacement
				c.root.Children[0] = replacement.Root
			case "owner":
				tree, owner = tree.Dispose(owner).Mount(Root(), "save")
			case "hide":
				c.root.Children = nil
			case "focus":
				c.focus.Focus(c.focus.Controls[0], true)
			case "malformed":
				e.Control.Bounds = []ui.Rect{{}}
			}
			if err = s.Send(change); err != nil {
				t.Fatal(err)
			}
			err = s.a.control(e, true)
			if change == "tick" {
				if err != nil || s.Model().Count != 1 {
					t.Fatal(err, s.Model())
				}
			} else if err == nil || s.Model().Count != 0 {
				t.Fatal("unsafe click", change, s.Model())
			}
			if s.a.control(e, true) == nil {
				t.Fatal("duplicate")
			}
		})
	}
}

func TestNativeCompletionBeforeClick(t *testing.T) {
	mode := os.Getenv("VOA_ACTOR_NATIVE")
	if mode == "" {
		t.Skip("requires native renderer")
	}
	backend := map[string]ui.Renderer{"cpu": ui.CPU, "gpu": ui.GPU, "auto": ui.Auto}[mode]
	w, atlas, err := ui.OpenRenderer("Control admission", 400, 300, backend)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	defer atlas.Close()
	for _, msg := range []string{"tick", "disable"} {
		func() {
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			gate := make(chan struct{})
			p := controlledSave()
			p.Init = []Command{{Kind: "read", Key: "status"}}
			p.Service = func(ctx context.Context, _ Request) string {
				select {
				case <-gate:
				case <-ctx.Done():
				}
				return msg
			}
			a := newActor(ctx, p, 1)
			started, done := make(chan error, 1), make(chan struct{})
			go a.serve(ctx, started, done)
			defer func() { cancel(); <-done }()
			if err := <-started; err != nil {
				t.Fatal(err)
			}
			r := engine.NewRenderer(w, atlas)
			snap, ok, err := a.mail.After(0)
			if err != nil || !ok {
				t.Fatal(err)
			}
			if err = r.Apply(snap); err != nil {
				t.Fatal(err)
			}
			if _, err = r.Present(""); err != nil {
				t.Fatal(err)
			}
			x, y, ok := r.Displayed.Point(0, "Save")
			if !ok {
				t.Fatal("missing Save")
			}
			input, err := w.InjectControl(ui.ControlInput{Kind: 2, X: x, Y: y})
			if err != nil {
				t.Fatal(err)
			}
			e := controlEvent(r, input)
			close(gate)
			for {
				if _, ok, _ := a.mail.After(1); ok {
					break
				}
				if ctx.Err() != nil {
					t.Fatal(ctx.Err())
				}
				time.Sleep(time.Millisecond)
			}
			select {
			case ack := <-a.input.OfferTracked(e):
				if (ack.Err == nil) != (msg == "tick") {
					t.Fatal(ack)
				}
			case <-ctx.Done():
				t.Fatal("unacknowledged control")
			}
			cancel()
			<-done
			if msg == "tick" && a.model.Count != 1 || msg == "disable" && a.model.Count != 0 {
				t.Fatal(a.model)
			}
		}()
	}
}

func TestControlFocusAndGestureEpoch(t *testing.T) {
	p := fixture()
	var slider, editor *ui.Control
	var text *ui.Signal[string]
	var level *ui.Signal[int]
	p.Controls = func(c *Controls[sample, string]) *ui.FocusScope {
		text = c.Scope.State("")
		level = c.Scope.State(50)
		slider = ui.Slider(c.Scope, "Level", level, ui.ControlOptions{})
		editor = ui.TextInput(c.Scope, "Title", text, ui.ControlOptions{})
		return ui.NewFocusScope(ui.Box("p-4", editor.Root, slider.Root), editor, slider)
	}
	s, err := NewStory(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := s.a.controls
	layout := func() { c.root.Layout(ui.Rect{W: 400, H: 300}) }
	send := func(msg string) {
		t.Helper()
		if err := s.Send(msg); err != nil {
			t.Fatal(err)
		}
	}
	input := func(rev uint64, kind, key int, x, y float64) error {
		return s.a.control(transport.Event{Revision: rev, Control: &scene.ControlFrame{Input: ui.ControlInput{Kind: kind, Key: key, Text: "x", X: x, Y: y}}}, true)
	}
	c.focus.Focus(editor, true)
	send("focus")
	layout()
	rev := s.a.revision
	send("tick")
	if err := input(rev, 4, 0, 0, 0); err != nil || text.Peek() != "x" {
		t.Fatal(err, text.Peek())
	}
	layout()
	rev = s.a.revision
	b := slider.Root.Children[0].Bounds
	x, y := b.X+b.W/2, b.Y+b.H/2
	if err := input(rev, 7, 0, x, y); err != nil {
		t.Fatal(err)
	}
	if input(rev, 5, 1073741903, 0, 0) == nil || input(rev, 4, 0, 0, 0) == nil {
		t.Fatal("stale editor event")
	}
	rev = s.a.revision
	send("tick")
	if err := input(rev, 6, 0, b.X+b.W-1, y); err != nil || level.Peek() <= 50 {
		t.Fatal("drag lost", err, level.Peek())
	}
	rev = s.a.revision
	if err := input(rev, 5, 27, 0, 0); err != nil || level.Peek() != 50 {
		t.Fatal("cancellation failed", err)
	}
	if input(rev, 2, 0, b.X+b.W-1, y) == nil || level.Peek() != 50 {
		t.Fatal("obsolete release applied")
	}
}

func TestCompatibleClickStillValidatesCancellation(t *testing.T) {
	p := fixture()
	var source behavior.InputSource
	p.Controls = func(c *Controls[sample, string]) *ui.FocusScope {
		b := ui.ActionButton(c.Scope, "Save", func() { c.Send("saved") }, ui.ControlOptions{BeforeAction: func(d *behavior.ChangeDetails) { source = d.Source; d.Cancel() }})
		return ui.NewFocusScope(ui.Box("", b.Root), b)
	}
	s, err := NewStory(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := s.a.controls
	c.root.Layout(ui.Rect{W: 400, H: 300})
	b := c.focus.Controls[0].Root.Bounds
	if err = s.Send("tick"); err != nil {
		t.Fatal(err)
	}
	err = s.a.control(transport.Event{Revision: 1, Control: &scene.ControlFrame{Input: ui.ControlInput{Kind: 2, X: b.X + b.W/2, Y: b.Y + b.H/2}}}, true)
	if err != nil || source != behavior.SourcePointer || s.Model().Count != 0 {
		t.Fatal(err, source, s.Model())
	}
}
