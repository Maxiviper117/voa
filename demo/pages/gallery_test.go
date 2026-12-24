package pages

import (
	"testing"

	"github.com/Maxiviper117/voa/ui"
)

func TestKitchenPanelFocusAndReset(t *testing.T) {
	k, story, err := KitchenStory()
	if err != nil {
		t.Fatal(err)
	}
	defer story.Close()
	k.Focus.Tab(false)
	if k.Focus.Focused != k.Collapse {
		t.Fatal("expected sidebar toggle")
	}
	k.Focus.Tab(false)
	if k.Focus.Focused != k.Menu[0] {
		t.Fatal("expected active page")
	}
	k.Focus.Tab(false)
	if k.Focus.Focused != k.Form.Save {
		t.Fatal("first gallery tab stop should focus Save")
	}
	for _, c := range k.Focus.Controls {
		if c == k.Dialog.Cancel || c == k.Dialog.Confirm {
			t.Fatal("modal control leaked into page focus order")
		}
	}
	k.Focus.Tab(false)
	resetControl := k.Focus.Focused
	k.Focus.Focus(k.Toggles.Alerts, true)
	if err := story.Control(ui.ControlInput{Kind: 5, Key: 32}); err != nil {
		t.Fatal(err)
	}
	if k.Settings.EmailAlerts.Peek() {
		t.Fatal("toggle did not update preferences")
	}
	k.Focus.Focus(resetControl, true)
	if err := story.Control(ui.ControlInput{Kind: 5, Key: 13}); err != nil {
		t.Fatal(err)
	}
	if !k.Settings.EmailAlerts.Peek() {
		t.Fatal("form reset did not reach toggles panel")
	}
}

func TestBehaviorLabPanelComposition(t *testing.T) {
	p, story, err := BehaviorStory()
	if err != nil {
		t.Fatal(err)
	}
	defer story.Close()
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
	p.Focus.Focus(p.Virtual.Next, true)
	if err := story.Control(ui.ControlInput{Kind: 5, Key: 13}); err != nil {
		t.Fatal(err)
	}
	if p.Virtual.Offset.Peek() != 160 || len(p.Virtual.List.Children) != 5 {
		t.Fatal("unexpected virtual window after paging")
	}
}
