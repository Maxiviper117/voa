package app

import (
	"github.com/Maxiviper117/voa/behavior"
	transport "github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/ui"
	"testing"
)

func TestAccessibilityActorAdmission(t *testing.T) {
	p := fixture()
	var source behavior.InputSource
	p.Controls = func(c *Controls[sample, string]) *ui.FocusScope {
		v := BindControl(c, func(m sample) bool { return m.Count%2 == 0 }, func(bool) string { return "saved" })
		control := ui.Switch(c.Scope, "Switch", v, ui.ControlOptions{BeforeAction: func(d *behavior.ChangeDetails) { source = d.Source }})
		return ui.NewFocusScope(ui.Box("", control.Root), control)
	}
	s, e := NewStory(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	c := s.a.controls
	id := c.accessibility[c.focus.Controls[0]]
	if id == 0 {
		t.Fatal("no identity")
	}
	click := func(seq, revision, target uint64) error {
		return s.a.control(transport.Event{Seq: seq, Revision: revision, Control: &scene.ControlFrame{Input: scene.ControlInput{Kind: scene.AccessibilityClickKind, AccessibilityID: target, AccessibilityRevision: revision}}}, true)
	}
	// Even an otherwise compatible update invalidates a stale native offer.
	if e = s.Send("tick"); e != nil {
		t.Fatal(e)
	}
	if e = click(1, 1, id); e == nil || s.Model().Count != 0 {
		t.Fatal("accepted stale offer", e, s.Model())
	}
	if e = click(2, s.a.revision, id); e != nil || s.Model().Count != 1 || source != behavior.SourceAccessibility {
		t.Fatal(e, s.Model(), source)
	}
	if c.accessibility[c.focus.Controls[0]] != id {
		t.Fatal("identity changed on update")
	}
	// Visually identical replacement must not inherit the retired control's ID.
	replacement := ui.Switch(c.Scope, "Switch", c.Scope.State(false), ui.ControlOptions{})
	c.focus.Root.Children[0] = replacement.Root
	c.focus.Controls[0] = replacement
	if e = s.Send("tick"); e != nil {
		t.Fatal(e)
	}
	if c.accessibility[replacement] == id || c.accessibility[replacement] == 0 {
		t.Fatal("identity reused")
	}
	if e = click(3, s.a.revision, id); e == nil || s.Model().Count != 1 {
		t.Fatal("retired target changed model", e, s.Model())
	}
}
