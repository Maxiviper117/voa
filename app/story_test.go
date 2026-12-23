package app

import (
	"context"
	transport "github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/ui"
	"testing"
)

func TestReplayEviction(t *testing.T) {
	p := fixture()
	p.History = &History[sample, string]{}
	p.Service = func(context.Context, Request) string { panic("unexpected I/O") }
	p.Feature = Reduce[sample, string, None](func(m sample, msg string) transition {
		m.Count++
		return Next[sample, string, None](m).Issue(Command{Key: "save", Kind: "save", Payload: msg})
	})
	s, err := NewStory(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for range 80 {
		if err := s.Send("private"); err != nil {
			t.Fatal(err)
		}
	}
	log := p.History.Entries()
	if len(log) != 64 || log[0].Sequence != 18 || log[0].Commands != 1 {
		t.Fatal(log)
	}
	if _, err := p.History.Replay(p, 17); err == nil {
		t.Fatal("evicted")
	}
	preview, err := p.History.Replay(p, 43)
	if err != nil {
		t.Fatal(err)
	}
	defer preview.Close()
	if preview.Model().Count != 42 || s.Model().Count != 80 || len(preview.a.jobs.active) != 0 || len(s.a.jobs.active) != 0 {
		t.Fatal("preview divergence")
	}
}

func TestRapidInputAndRemount(t *testing.T) {
	p := fixture()
	tree, id := Tree{}.Mount(Root(), "detail")
	p.Scopes = func(sample) Tree { return tree }
	p.View = func(v *View[string], m sample) *ui.Node {
		v.Focus(ui.KeyRef{ID: 1}, uint64(m.Count+1), func(text string, _ bool) string { return text })
		return v.ActionAt(id, "click", ui.Button("Go", "", nil), "saved")
	}
	s, err := NewStory(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	click := transport.Event{Kind: "click", Revision: 1, Target: ui.KeyRef{Epoch: 1}}
	text := transport.Event{Kind: "text", Revision: 1, Target: ui.KeyRef{ID: 1}, FocusToken: 1, Text: "a"}
	if _, ok := s.a.resolve(text); !ok {
		t.Fatal("initial focus")
	}
	for range 3 {
		msg, ok := s.a.resolve(click)
		if !ok || s.Send(msg) != nil {
			t.Fatal("lost click")
		}
	}
	if _, ok := s.a.resolve(text); ok {
		t.Fatal("obsolete focus")
	}
	tree, id = tree.Dispose(id).Mount(Root(), "detail")
	if err := s.Send("idle"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.a.resolve(click); ok {
		t.Fatal("stale click")
	}
}
