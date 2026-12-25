package app

import (
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/ui"
	"testing"
	"time"
)

func TestDropTargetGeneration(t *testing.T) {
	type model struct {
		Show  bool
		Files bool
		Last  string
	}
	p := Program[model, string]{Initial: model{Show: true}, Window: Window{Width: 400, Height: 300}, Clone: func(m model) model { return m }, Feature: Reduce[model, string, None](func(m model, msg string) Step[model, string, None] {
		switch msg {
		case "hide":
			m.Show = false
		case "show":
			m.Show = true
		case "format":
			m.Files = !m.Files
		default:
			m.Last = msg
		}
		return Next[model, string, None](m)
	}), View: func(v *View[string], m model) *ui.Node {
		n := ui.Box("", ui.Text("Drop here", ""))
		if m.Show {
			format := DropText
			if m.Files {
				format = DropFiles
			}
			return v.DropTarget("zone", n, format, func(d Dropped) string { return d.Text })
		}
		return n
	}}
	s, e := NewStory(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	a := s.a
	current := func() scene.DropEvent {
		d := a.view.drops["zone"]
		return scene.DropEvent{ID: d.id, Revision: a.revision, Serial: 1, Format: scene.DropText, Text: "payload"}
	}
	first := current()
	if msg, ok := a.resolveDrop(first); !ok || msg != "payload" {
		t.Fatal(msg, ok)
	}
	if _, ok := a.resolveDrop(first); ok {
		t.Fatal("duplicate serial")
	}
	if e := s.Send("hide"); e != nil {
		t.Fatal(e)
	}
	first.Serial = 2
	if _, ok := a.resolveDrop(first); ok {
		t.Fatal("hidden zone accepted")
	}
	if e := s.Send("show"); e != nil {
		t.Fatal(e)
	}
	if _, ok := a.resolveDrop(first); ok {
		t.Fatal("stale zone generation accepted")
	}
	fresh := current()
	fresh.Serial = 3
	if fresh.ID == first.ID {
		t.Fatal("generation reused")
	}
	if e := s.Send("format"); e != nil {
		t.Fatal(e)
	}
	if _, ok := a.resolveDrop(fresh); ok {
		t.Fatal("wrong format accepted")
	}
	if e := s.Send("format"); e != nil {
		t.Fatal(e)
	}
	latest := current()
	latest.Serial = 4
	expired := latest
	expired.Expires = time.Unix(100, 0)
	if _, ok := a.resolveDropAt(expired, time.Unix(101, 0)); ok {
		t.Fatal("expired native drop accepted")
	}
	if msg, ok := a.resolveDrop(latest); !ok || msg != "payload" {
		t.Fatal("current zone rejected", msg, ok)
	}
}
