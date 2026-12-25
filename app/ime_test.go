package app

import (
	"context"
	transport "github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/ui"
	"strings"
	"testing"
	"time"
)

func TestIMEActorReceipt(t *testing.T) {
	type model struct {
		Value  string
		Writes int
	}
	p := Program[model, string]{Window: Window{Width: 400, Height: 300}, Initial: model{Value: "initial"}, Clone: func(m model) model { return m }, Feature: Reduce[model, string, None](func(m model, msg string) Step[model, string, None] {
		if msg != "" && !strings.Contains(msg, "reject") {
			m.Value = msg
			m.Writes++
		}
		return Next[model, string, None](m)
	}), Controls: func(c *Controls[model, string]) *ui.FocusScope {
		v := BindControl(c, func(m model) string { return m.Value }, func(v string) string { return v })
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
	send := func(input ui.ControlInput) {
		t.Helper()
		select {
		case d := <-a.input.OfferTracked(transport.Event{Revision: rev, Control: &scene.ControlFrame{Input: input}}):
			if d.Err != nil {
				t.Fatal(d.Err)
			}
			rev = d.Revision
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	gen := func() uint64 {
		t.Helper()
		snap, _, err := a.mail.After(0)
		if err != nil {
			t.Fatal(err)
		}
		return snap.Root.Children[0].IMEGeneration
	}
	send(ui.ControlInput{Kind: 5, Key: 9})
	send(ui.ControlInput{Kind: 5, Ctrl: true, Key: 'a'})
	g := gen()
	if g == 0 {
		t.Fatal("focus context absent")
	}
	edit := func(s uint64, v string) {
		send(ui.ControlInput{Kind: scene.IMECommitKind, IMEGeneration: g, IMESerial: s, Text: v})
	}
	edit(1, "日本語")
	if gen() != g {
		t.Fatal("controlled commit reset context")
	}
	edit(1, "duplicate")
	edit(2, " 😀")
	if gen() != g {
		t.Fatal("sequential commit reset context")
	}
	edit(3, "reject")
	if gen() == g {
		t.Fatal("rejected reducer left stale context")
	}
	edit(4, "stale")
	cancel()
	<-done
	if a.model.Value != "日本語 😀" || a.model.Writes != 2 {
		t.Fatal(a.model)
	}
}
