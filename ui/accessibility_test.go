package ui

import (
	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/internal/scene"
	"math"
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

func TestAccessibilityRangeBehavior(t *testing.T) {
	scope := NewRuntime().Scope()
	defer scope.Dispose()
	v := scope.State(40)
	disabled := scope.State(false)
	veto := true
	var source behavior.InputSource
	slider := Slider(scope, "Volume", v, ControlOptions{Disabled: disabled, BeforeAction: func(d *behavior.ChangeDetails) {
		source = d.Source
		if veto {
			d.Cancel()
		}
	}})
	editor := TextInput(scope, "Private", scope.State("secret"), ControlOptions{})
	button := ActionButton(scope, "Reset", func() { v.Set(40) }, ControlOptions{})
	f := NewFocusScope(Box("", slider.Root, button.Root, editor.Root), slider, button, editor)
	f.Focus(editor, false)
	action := func(a scene.AccessibleAction, p float64) bool { return f.ActivateAccessibility(slider, a, p) }
	if len(f.AccessibilityControls()) != 2 || action(scene.AccessibleSetProgress, 88) || v.Peek() != 40 || source != behavior.SourceAccessibility {
		t.Fatal("veto or metadata")
	}
	veto = false
	if !action(scene.AccessibleSetProgress, 87.6) || v.Peek() != 88 || f.Focused != editor {
		t.Fatal("range")
	}
	if !action(scene.AccessibleIncrement, 0) || v.Peek() != 93 || !action(scene.AccessibleIncrement, 0) || v.Peek() != 98 || !action(scene.AccessibleIncrement, 0) || v.Peek() != 100 {
		t.Fatal("clamp")
	}
	if !action(scene.AccessibleDecrement, 0) || v.Peek() != 95 || action(scene.AccessibleClick, 0) || action(scene.AccessibleSetProgress, math.NaN()) {
		t.Fatal("invalid")
	}
	disabled.Set(true)
	if action(scene.AccessibleDecrement, 0) || v.Peek() != 95 {
		t.Fatal("disabled")
	}
	disabled.Set(false)
	if !f.ActivateAccessibility(button, scene.AccessibleClick, 0) || v.Peek() != 40 {
		t.Fatal("button")
	}
	f.ShowOverlay(Box("", Text("Modal", "")))
	if len(f.AccessibilityControls()) != 0 || action(scene.AccessibleSetProgress, 10) {
		t.Fatal("modal leakage")
	}
}
