package app

import (
	"context"
	transport "github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/ui"
	"testing"
	"time"
)

func TestClipboardActorReceipt(t *testing.T) {
	type model struct {
		Value  string
		Writes int
	}
	p := Program[model, string]{Window: Window{Width: 400, Height: 300}, Initial: model{Value: "start"}, Clone: func(m model) model { return m }, Feature: Reduce[model, string, None](func(m model, msg string) Step[model, string, None] {
		if msg != "" {
			m.Value = msg
			m.Writes++
		}
		return Next[model, string, None](m)
	}), Controls: func(c *Controls[model, string]) *ui.FocusScope {
		v := BindControl(c, func(m model) string { return m.Value }, func(s string) string { return s })
		editor := ui.TextInput(c.Scope, "Editor", v, ui.ControlOptions{})
		return ui.NewFocusScope(ui.Box("", editor.Root), editor)
	}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	a := newActor(ctx, p, 1)
	started, done := make(chan error, 1), make(chan struct{})
	go a.serve(ctx, started, done)
	defer func() { cancel(); <-done }()
	if err := <-started; err != nil {
		t.Fatal(err)
	}
	rev := uint64(1)
	send := func(input ui.ControlInput) transport.Delivery {
		t.Helper()
		receipt := a.input.OfferTracked(transport.Event{Revision: rev, Control: &scene.ControlFrame{Input: input}})
		select {
		case d := <-receipt:
			if d.Err != nil {
				t.Fatal(d.Err)
			}
			rev = d.Revision
			return d
		case <-ctx.Done():
			t.Fatal(ctx.Err())
			return transport.Delivery{}
		}
	}
	send(ui.ControlInput{Kind: 5, Key: 9})
	send(ui.ControlInput{Kind: 5, Key: 'a', Ctrl: true})
	d := send(ui.ControlInput{Kind: 5, Key: 'v', Ctrl: true})
	if d.Clipboard.ID == 0 || d.Clipboard.Write || d.Clipboard.Text != "" {
		t.Fatal(d.Clipboard)
	}
	// The actor publishes no data edit merely because a paste was requested.
	send(ui.ControlInput{Kind: scene.ClipboardResultKind, ClipboardID: d.Clipboard.ID, ClipboardOK: true, Text: "new value"})
	send(ui.ControlInput{Kind: scene.ClipboardResultKind, ClipboardID: d.Clipboard.ID, ClipboardOK: true, Text: "duplicate"})
	cancel()
	<-done
	if a.model.Value != "new value" || a.model.Writes != 1 {
		t.Fatal(a.model)
	}
}
