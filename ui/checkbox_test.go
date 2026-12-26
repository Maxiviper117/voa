package ui

import (
	"testing"

	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/signal"
)

func TestTriStateCheckboxControlledAccessibility(t *testing.T) {
	s := NewRuntime().Scope()
	defer s.Dispose()
	var requested []CheckboxState
	v, publish := signal.Controlled(s.Scope, CheckboxMixed, func(next CheckboxState) { requested = append(requested, next) })
	disabled := s.State(false)
	var source behavior.InputSource
	veto := true
	c := TriStateCheckbox(s, "All", v, ControlOptions{Disabled: disabled, BeforeAction: func(d *behavior.ChangeDetails) {
		source = d.Source
		if veto {
			d.Cancel()
		}
	}})
	editor := TextInput(s, "private", s.State("secret"), ControlOptions{})
	f := NewFocusScope(Box("", c.Root, editor.Root), c, editor)
	f.Focus(editor, false)
	action := func() bool { return f.ActivateAccessibility(c, scene.AccessibleClick, 0) }
	m, ok := c.AccessibilityProjection()
	if !ok || !m.Mixed || m.Checked || m.Role != scene.AccessibleCheckboxRole || action() || len(requested) != 0 || source != behavior.SourceAccessibility {
		t.Fatal("veto or mixed metadata", m, requested)
	}
	veto = false
	if !action() || len(requested) != 1 || requested[0] != CheckboxChecked || v.Peek() != CheckboxMixed || f.Focused != editor {
		t.Fatal("mixed intent", requested, v.Peek())
	}
	publish(CheckboxChecked)
	m, _ = c.AccessibilityProjection()
	if m.Mixed || !m.Checked || !action() || len(requested) != 2 || requested[1] != CheckboxUnchecked {
		t.Fatal("checked intent", m, requested)
	}
	publish(CheckboxUnchecked)
	disabled.Set(true)
	if action() || len(requested) != 2 {
		t.Fatal("disabled")
	}
	disabled.Set(false)
	f.ShowOverlay(Box("", Text("Modal", "")))
	if action() || len(f.AccessibilityControls()) != 0 {
		t.Fatal("modal")
	}
	f.CloseOverlay()
	// Legacy boolean + mixed signals still share the primitive and canonicalize
	// ambiguous checked+mixed into mixed-only semantic metadata.
	legacy := Checkbox(s, "Legacy", s.State(true), ControlOptions{Indeterminate: s.State(true)})
	m, ok = legacy.AccessibilityProjection()
	if !ok || !m.Mixed || m.Checked {
		t.Fatal("legacy projection", m)
	}
}

func TestTriStateCheckboxKeyboardAndPointer(t *testing.T) {
	s := NewRuntime().Scope()
	defer s.Dispose()
	v := s.State(CheckboxMixed)
	var source behavior.InputSource
	c := TriStateCheckbox(s, "All", v, ControlOptions{BeforeAction: func(d *behavior.ChangeDetails) { source = d.Source }})
	root := Box("", c.Root)
	root.Layout(Rect{X: 0, Y: 0, W: 300, H: 100})
	f := NewFocusScope(root, c)
	f.Focus(c, false)
	f.Handle(ControlInput{Kind: 5, Key: 32})
	if v.Peek() != CheckboxChecked || source != behavior.SourceKeyboard {
		t.Fatal("keyboard", v.Peek(), source)
	}
	b := c.Root.Bounds
	f.Handle(ControlInput{Kind: 1, X: b.X + b.W/2, Y: b.Y + b.H/2})
	f.Handle(ControlInput{Kind: 2, X: b.X + b.W/2, Y: b.Y + b.H/2})
	if v.Peek() != CheckboxUnchecked || source != behavior.SourcePointer {
		t.Fatal("pointer", v.Peek(), source)
	}
}
