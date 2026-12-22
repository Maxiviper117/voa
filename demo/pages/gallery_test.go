package pages

import (
	"testing"

	"github.com/Maxiviper117/voa/ui"
)

func TestKitchenPanelFocusAndReset(t *testing.T) {
	k := NewKitchen()
	defer k.Scope.Dispose()
	k.Focus.Tab(false)
	if k.Focus.Focused != k.Form.Save {
		t.Fatal("first tab should focus Save")
	}
	for _, c := range k.Focus.Controls {
		if c == k.Dialog.Cancel || c == k.Dialog.Confirm {
			t.Fatal("modal control leaked into page focus order")
		}
	}
	k.Focus.Tab(false)
	reset := k.Focus.Focused
	k.Toggles.Alerts.Activate()
	if k.Settings.EmailAlerts.Peek() {
		t.Fatal("toggle did not update preferences")
	}
	reset.Activate()
	if !k.Settings.EmailAlerts.Peek() {
		t.Fatal("form reset did not reach toggles panel")
	}
}

func TestBehaviorLabPanelComposition(t *testing.T) {
	s := ui.NewRuntime().Scope()
	defer s.Dispose()
	p, err := NewBehaviorLab(s)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[*ui.Control]bool{}
	for _, c := range p.Focus.Controls {
		if seen[c] {
			t.Fatal("control registered twice")
		}
		seen[c] = true
	}
	if !seen[p.Projects.Search.Input] || !seen[p.Commands.Search.Input] || !seen[p.Virtual.Next] || !seen[p.Actions.Checkbox] {
		t.Fatal("missing panel control")
	}
	p.Projects.Search.Query.Set("atlas")
	if p.Commands.Search.Query.Peek() != "" {
		t.Fatal("picker queries share state")
	}
	p.Virtual.Next.Activate()
	if p.Virtual.Offset.Peek() != 160 || len(p.Virtual.List.Children) != 5 {
		t.Fatal("unexpected virtual window after paging")
	}
}
