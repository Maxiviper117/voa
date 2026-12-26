package ui

import (
	"github.com/Maxiviper117/voa/behavior"
	"testing"
)

func TestAccessibilitySwitchBehavior(t *testing.T) {
	rt := NewRuntime()
	scope := rt.Scope()
	defer scope.Dispose()
	value := scope.State(true)
	disabled := scope.State(false)
	veto := true
	var source behavior.InputSource
	c := Switch(scope, "Switch", value, ControlOptions{Disabled: disabled, BeforeAction: func(d *behavior.ChangeDetails) {
		source = d.Source
		if veto {
			d.Cancel()
		}
	}})
	editor := TextInput(scope, "Private", scope.State("secret"), ControlOptions{})
	f := NewFocusScope(Box("", c.Root, editor.Root), c, editor)
	f.Focus(editor, false)
	if len(f.AccessibilitySwitches()) != 1 || f.AccessibilitySwitches()[0] != c {
		t.Fatal("private value projected")
	}
	if f.ActivateAccessibilitySwitch(c) || !value.Peek() || source != behavior.SourceAccessibility {
		t.Fatal("veto or source")
	}
	veto = false
	if !f.ActivateAccessibilitySwitch(c) || value.Peek() || f.Focused != editor {
		t.Fatal("activation did not preserve keyboard focus")
	}
	disabled.Set(true)
	if f.ActivateAccessibilitySwitch(c) || len(f.AccessibilitySwitches()) != 1 {
		t.Fatal("disabled semantics")
	}
	disabled.Set(false)
	f.ShowOverlay(Box("", Text("Modal", "")))
	if len(f.AccessibilitySwitches()) != 0 || f.ActivateAccessibilitySwitch(c) {
		t.Fatal("modal leakage")
	}
	f.CloseOverlay()
	if !f.ActivateAccessibilitySwitch(c) || !value.Peek() {
		t.Fatal("restored switch")
	}
}
