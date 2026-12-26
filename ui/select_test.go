package ui

import (
	"strings"
	"testing"

	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/signal"
)

func TestAccessibilitySelectControlledModal(t *testing.T) {
	s := NewRuntime().Scope()
	defer s.Dispose()
	var f *FocusScope
	var requests []string
	v, publish := signal.Controlled(s.Scope, "Balanced", func(next string) { requests = append(requests, next) })
	disabled := s.State(false)
	veto := true
	var source behavior.InputSource
	selectControl := Select(s, "Quality", v, []string{"Balanced", "High"}, func() *FocusScope { return f }, ControlOptions{Disabled: disabled, BeforeAction: func(d *behavior.ChangeDetails) {
		source = d.Source
		if veto {
			d.Cancel()
		}
	}})
	editor := TextInput(s, "Private", s.State("secret"), ControlOptions{})
	root := Box("", selectControl.Root, editor.Root)
	root.Layout(Rect{W: 360, H: 640})
	f = NewFocusScope(root, selectControl.Control, editor)
	f.Focus(editor, false)
	click := func(c *Control) bool { return f.ActivateAccessibility(c, scene.AccessibleClick, 0) }
	m, ok := selectControl.AccessibilityProjection()
	if !ok || m.Role != scene.AccessibleSelectRole || m.Value != "Balanced" || click(selectControl.Control) || source != behavior.SourceAccessibility || f.OverlayOpen() {
		t.Fatal("trigger", m)
	}
	veto = false
	if !click(selectControl.Control) || !f.OverlayOpen() || len(f.AccessibilityControls()) != 3 || f.Focused == editor {
		t.Fatal("open")
	}
	a, b, cancel := selectControl.Popup.Controls[0], selectControl.Popup.Controls[1], selectControl.Popup.Controls[2]
	aMeta, _ := a.AccessibilityProjection()
	bMeta, _ := b.AccessibilityProjection()
	if aMeta.Role != scene.AccessibleOptionRole || !aMeta.Checked || bMeta.Checked || aMeta.Value != "" || click(selectControl.Control) {
		t.Fatal("option projection", aMeta, bMeta)
	}
	veto = true
	if click(b) || len(requests) != 0 || !f.OverlayOpen() {
		t.Fatal("veto choice")
	}
	veto = false
	disabled.Set(true)
	if click(b) || len(requests) != 0 || !f.OverlayOpen() {
		t.Fatal("disabled choice")
	}
	if !click(cancel) || f.OverlayOpen() || f.Focused != editor || len(requests) != 0 {
		t.Fatal("disabled cancel restore")
	}
	disabled.Set(false)
	if !click(selectControl.Control) || !click(a) || f.OverlayOpen() || len(requests) != 1 || requests[0] != "Balanced" || f.Focused != editor {
		t.Fatal("selected option close", requests)
	}
	if click(b) {
		t.Fatal("retired option")
	}
	if !click(selectControl.Control) || !click(b) || f.OverlayOpen() || len(requests) != 2 || requests[1] != "High" || v.Peek() != "Balanced" {
		t.Fatal("controlled request", requests)
	}
	publish("High")
	m, _ = selectControl.AccessibilityProjection()
	if m.Value != "High" || f.Focused != editor || len(f.AccessibilityControls()) != 1 {
		t.Fatal("published value", m)
	}
	publish(strings.Repeat("x", scene.MaxAccessibleTextBytes+1))
	if _, ok := selectControl.AccessibilityProjection(); ok || len(f.AccessibilityControls()) != 0 {
		t.Fatal("oversized value")
	}
}
