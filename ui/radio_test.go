package ui

import (
	"testing"

	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/signal"
)

func TestAccessibilityRadioControlledChoice(t *testing.T) {
	s := NewRuntime().Scope()
	defer s.Dispose()
	var requests []string
	v, publish := signal.Controlled(s.Scope, "a", func(next string) { requests = append(requests, next) })
	disabled := s.State(false)
	veto := true
	var source behavior.InputSource
	a := Radio(s, "A", v, "a", ControlOptions{})
	b := Radio(s, "B", v, "b", ControlOptions{Disabled: disabled, BeforeAction: func(d *behavior.ChangeDetails) {
		source = d.Source
		if veto {
			d.Cancel()
		}
	}})
	editor := TextInput(s, "Private", s.State("secret"), ControlOptions{})
	f := NewFocusScope(Box("", a.Root, b.Root, editor.Root), a, b, editor)
	f.Focus(editor, false)
	click := func(c *Control) bool { return f.ActivateAccessibility(c, scene.AccessibleClick, 0) }
	if click(a) || click(b) || len(requests) != 0 || source != behavior.SourceAccessibility {
		t.Fatal("selected or veto", requests, source)
	}
	veto = false
	disabled.Set(true)
	if click(b) || len(requests) != 0 {
		t.Fatal("disabled")
	}
	disabled.Set(false)
	if !click(b) || len(requests) != 1 || requests[0] != "b" || v.Peek() != "a" || f.Focused != editor {
		t.Fatal("controlled request", requests, v.Peek())
	}
	publish("b")
	x, _ := a.AccessibilityProjection()
	y, _ := b.AccessibilityProjection()
	if x.Checked || !y.Checked || x.Mixed || y.Mixed || click(b) || len(requests) != 1 {
		t.Fatal("exclusive selection", x, y)
	}
	f.ShowOverlay(Box("", Text("Modal", "")))
	if click(a) || len(f.AccessibilityControls()) != 0 {
		t.Fatal("modal")
	}
	f.CloseOverlay()
	if !click(a) || len(requests) != 2 || requests[1] != "a" {
		t.Fatal("return", requests)
	}
}
