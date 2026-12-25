package app

import (
	"context"
	"github.com/Maxiviper117/voa/internal/platform/imeowner"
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

func TestIMECompositionActorProjection(t *testing.T) {
	type model struct {
		Value  string
		Writes int
	}
	p := Program[model, string]{Window: Window{Width: 400, Height: 300}, Initial: model{Value: "old"}, Clone: func(m model) model { return m }, Feature: Reduce[model, string, None](func(m model, msg string) Step[model, string, None] {
		if msg != "" && !strings.Contains(msg, "reject") {
			m.Value = msg
			m.Writes++
		}
		return Next[model, string, None](m)
	}), Controls: func(c *Controls[model, string]) *ui.FocusScope {
		v := BindControl(c, func(m model) string { return m.Value }, func(v string) string { return v })
		ed := ui.TextInput(c.Scope, "Editor", v, ui.ControlOptions{AllowIMESurrounding: true})
		return ui.NewFocusScope(ui.Box("", ed.Root), ed)
	}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	a := newActor(ctx, p, 1)
	started, done := make(chan error, 1), make(chan struct{})
	go a.serve(ctx, started, done)
	joined := false
	defer func() {
		cancel()
		if !joined {
			<-done
		}
	}()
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
	snap := func() scene.SnapshotNode {
		t.Helper()
		s, _, err := a.mail.After(0)
		if err != nil {
			t.Fatal(err)
		}
		return s.Root.Children[0]
	}
	send(ui.ControlInput{Kind: 5, Key: 9})
	send(ui.ControlInput{Kind: 5, Ctrl: true, Key: 'a'})
	g := snap().IMEGeneration
	if g == 0 {
		t.Fatal("missing generation")
	}
	batch := func(serial uint64, u scene.IMEUpdate) {
		send(ui.ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: g, IMESerial: serial, IMEUpdate: u})
	}
	batch(1, scene.IMEUpdate{Preedit: scene.IMEPreedit{Text: "に", CursorBegin: 3, CursorEnd: 3}})
	s := snap()
	if s.Label != "old" || s.IMEPreedit == nil || s.IMEPreedit.Text != "に" {
		t.Fatal("preedit was not ephemeral", s)
	}
	batch(2, scene.IMEUpdate{Commit: "日本", Preedit: scene.IMEPreedit{Text: "語", CursorBegin: 3, CursorEnd: 3}})
	s = snap()
	if s.Label != "日本" || s.IMEGeneration != g || s.IMEPreedit == nil || s.IMEPreedit.Text != "語" {
		t.Fatal("projection did not preserve composition", s)
	}
	batch(3, scene.IMEUpdate{Commit: "reject", Preedit: scene.IMEPreedit{Text: "stale", CursorBegin: 5, CursorEnd: 5}})
	s = snap()
	if s.Label != "日本" || s.IMEGeneration == g || s.IMEPreedit != nil {
		t.Fatal("reducer rejection did not retire preedit", s)
	}
	batch(4, scene.IMEUpdate{Commit: "stale"})
	cancel()
	<-done
	joined = true
	if a.model.Writes != 1 || a.model.Value != "日本" {
		t.Fatal(a.model)
	}
}

func TestIMEDisjointActorReceipt(t *testing.T) {
	type model struct {
		Value  string
		Writes int
	}
	p := Program[model, string]{Window: Window{Width: 400, Height: 300}, Initial: model{Value: "A😀BC"}, Clone: func(m model) model { return m }, Feature: Reduce[model, string, None](func(m model, msg string) Step[model, string, None] {
		if msg != "" && !strings.Contains(msg, "reject") {
			m.Value = msg
			m.Writes++
		}
		return Next[model, string, None](m)
	}), Controls: func(c *Controls[model, string]) *ui.FocusScope {
		v := BindControl(c, func(m model) string { return m.Value }, func(v string) string { return v })
		ed := ui.TextInput(c.Scope, "Editor", v, ui.ControlOptions{AllowIMESurrounding: true})
		return ui.NewFocusScope(ui.Box("", ed.Root), ed)
	}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	a := newActor(ctx, p, 1)
	started, done := make(chan error, 1), make(chan struct{})
	go a.serve(ctx, started, done)
	joined := false
	defer func() {
		cancel()
		if !joined {
			<-done
		}
	}()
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
	snap := func() scene.SnapshotNode {
		t.Helper()
		s, _, err := a.mail.After(0)
		if err != nil {
			t.Fatal(err)
		}
		return s.Root.Children[0]
	}
	send(ui.ControlInput{Kind: 5, Key: 9})
	initial := snap()
	g, revision := initial.IMEGeneration, initial.IMERevision
	if g == 0 || revision == 0 || initial.Caret != 4 {
		t.Fatal(initial)
	}
	emit := func(id uint64, u scene.IMEUpdate) {
		send(ui.ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: g, IMESerial: id, IMEUpdate: u})
	}
	emit(1, scene.IMEUpdate{ContextRevision: revision, Mark: scene.IMEByteRange{Present: true, Start: 1, End: 5}})
	s := snap()
	if s.Label != "A😀BC" || s.Caret != 4 || s.IMEPreedit == nil || !s.IMEPreedit.MarkOnly || s.IMERevision != revision+1 {
		t.Fatal(s)
	}
	emit(2, scene.IMEUpdate{ContextRevision: s.IMERevision, Selection: scene.IMEByteSelection{Present: true, Cursor: 6, Anchor: 7}})
	s = snap()
	if s.Caret != 3 || s.SelectionStart != 3 || s.SelectionEnd != 4 || s.IMEPreedit == nil || s.IMEGeneration != g {
		t.Fatal("selection-only lost mark", s)
	}
	caret := scene.AndroidCommitCaret(1)
	emit(3, scene.IMEUpdate{ContextRevision: s.IMERevision, Commit: "é", CommitCaret: &caret})
	s = snap()
	if s.Label != "AéBC" || s.Caret != 2 || s.IMEGeneration != g || s.IMEPreedit != nil || s.IMERevision != revision+3 {
		t.Fatal("exact controlled receipt", s)
	}
	emit(4, scene.IMEUpdate{ContextRevision: revision, Commit: "stale"})
	if snap().Label != "AéBC" || snap().IMERevision != s.IMERevision {
		t.Fatal("stale revision applied")
	}
	emit(5, scene.IMEUpdate{ContextRevision: s.IMERevision, Commit: "reject", Replace: scene.IMEByteRange{Present: true, Start: 0, End: 1}, Mark: scene.IMEByteRange{Present: true, Start: 0, End: 1}})
	s = snap()
	if s.Label != "AéBC" || s.IMEGeneration == g || s.IMEPreedit != nil {
		t.Fatal("rejected controlled transaction survived", s)
	}
	emit(6, scene.IMEUpdate{ContextRevision: s.IMERevision, Commit: "stale"})
	cancel()
	<-done
	joined = true
	if a.model.Writes != 1 || a.model.Value != "AéBC" {
		t.Fatal(a.model)
	}
}

func TestIMEOwnerActorReceipt(t *testing.T) {
	type model struct {
		Value  string
		Writes int
	}
	p := Program[model, string]{Window: Window{Width: 400, Height: 300}, Initial: model{Value: "A😀BC"}, Clone: func(m model) model { return m }, Feature: Reduce[model, string, None](func(m model, msg string) Step[model, string, None] {
		if msg != "" && !strings.Contains(msg, "reject") {
			m.Value = msg
			m.Writes++
		}
		return Next[model, string, None](m)
	}), Controls: func(c *Controls[model, string]) *ui.FocusScope {
		v := BindControl(c, func(m model) string { return m.Value }, func(v string) string { return v })
		ed := ui.TextInput(c.Scope, "Editor", v, ui.ControlOptions{AllowIMESurrounding: true})
		return ui.NewFocusScope(ui.Box("", ed.Root), ed)
	}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	a := newActor(ctx, p, 1)
	started, done := make(chan error, 1), make(chan struct{})
	go a.serve(ctx, started, done)
	joined := false
	defer func() {
		cancel()
		if !joined {
			<-done
		}
	}()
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
	snap := func() scene.SnapshotNode {
		t.Helper()
		s, _, err := a.mail.After(0)
		if err != nil {
			t.Fatal(err)
		}
		return s.Root.Children[0]
	}
	send(ui.ControlInput{Kind: 5, Key: 9})
	focus := func() scene.IMEFocus {
		t.Helper()
		tree, e := scene.MountScene(snap(), nil)
		if e != nil {
			t.Fatal(e)
		}
		return tree.Root.BuildIMEFocus(scene.Rect{W: 1, H: 16})
	}
	var owner imeowner.Owner
	first := focus()
	if owner.Present(first) != imeowner.Opened || !owner.BeginBatch() || !owner.SetComposingRegion(1, 3) || !owner.SetComposingText("日本", 1) || !owner.SetSelection(5, 4) || !owner.EndBatch() {
		t.Fatal("native batch")
	}
	e, ok := owner.TakeUpdate()
	if !ok || e.IMEUpdate.HasCommit() {
		t.Fatal(e)
	}
	// Queue a second native edit while the first actor transaction is in flight.
	if !owner.CommitText("é", 1) {
		t.Fatal("native queued commit")
	}
	if _, ok := owner.TakeUpdate(); ok {
		t.Fatal("second in-flight")
	}
	if !owner.MarkDispatched(e.IMEGeneration, e.IMESerial) {
		t.Fatal("native dequeue")
	}
	send(e)
	s := snap()
	if s.Label != "A😀BC" || s.IMEPreedit == nil || s.IMEAcceptedSerial != e.IMESerial {
		t.Fatal("actor leaked composition", s)
	}
	receipt := focus()
	if owner.Present(first) != imeowner.Ignored || owner.Present(receipt) != imeowner.Acknowledged || owner.ResumeAfterBarrier(e.IMEGeneration, e.IMESerial) != imeowner.Ignored {
		t.Fatal("native first receipt", receipt)
	}
	if v, ok := owner.Query(); !ok || v.Text != "AéBC" || v.Cursor != 2 || v.Marked {
		t.Fatal(v, ok)
	}
	e, ok = owner.TakeUpdate()
	if !ok {
		t.Fatal("missing queued transaction")
	}
	if !owner.MarkDispatched(e.IMEGeneration, e.IMESerial) {
		t.Fatal("native dequeue")
	}
	send(e)
	s = snap()
	if s.Label != "AéBC" || s.Caret != 2 || s.IMEPreedit != nil || s.IMEAcceptedSerial != e.IMESerial || owner.Present(focus()) != imeowner.Acknowledged {
		t.Fatal("native commit receipt", s)
	}
	// Explicit empty composing text hides its reserved old text without
	// changing the model. Finishing it is an explicit committed deletion.
	if !owner.SetComposingRegion(1, 2) || !owner.SetComposingText("", 1) {
		t.Fatal("empty composition")
	}
	e, ok = owner.TakeUpdate()
	if !ok {
		t.Fatal("empty update")
	}
	if !owner.MarkDispatched(e.IMEGeneration, e.IMESerial) {
		t.Fatal("native dequeue")
	}
	send(e)
	s = snap()
	tree, err := scene.MountScene(s, nil)
	if err != nil || s.Label != "AéBC" || s.IMEPreedit == nil || !s.IMEPreedit.EmptyComposition || tree.Root.TextPresentation().Text != "ABC" || owner.Present(focus()) != imeowner.Acknowledged {
		t.Fatal("empty composing receipt", s, err)
	}
	if !owner.FinishComposingText() {
		t.Fatal("finish")
	}
	e, ok = owner.TakeUpdate()
	if !ok {
		t.Fatal("finish update")
	}
	if !owner.MarkDispatched(e.IMEGeneration, e.IMESerial) {
		t.Fatal("native dequeue")
	}
	send(e)
	if snap().Label != "ABC" || owner.Present(focus()) != imeowner.Acknowledged {
		t.Fatal("finish receipt")
	}
	// Rejected controlled candidate and queued edit never become committed.
	if !owner.CommitText("reject", 1) {
		t.Fatal("reject candidate")
	}
	e, ok = owner.TakeUpdate()
	if !ok || !owner.CommitText("unconfirmed", 1) {
		t.Fatal("queued candidate")
	}
	if !owner.MarkDispatched(e.IMEGeneration, e.IMESerial) {
		t.Fatal("native dequeue")
	}
	send(e)
	s = snap()
	if s.Label != "ABC" || s.IMEGeneration == first.Generation || owner.Present(focus()) != imeowner.Reset {
		t.Fatal("reducer rejection receipt", s)
	}
	if v, ok := owner.Query(); !ok || v.Text != "ABC" {
		t.Fatal(v, ok)
	}
	if _, ok := owner.TakeUpdate(); ok {
		t.Fatal("queued edits replayed after reject")
	}
	cancel()
	<-done
	joined = true
	if a.model.Writes != 2 || a.model.Value != "ABC" {
		t.Fatal(a.model)
	}
}
