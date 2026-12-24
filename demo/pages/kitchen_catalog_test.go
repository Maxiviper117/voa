package pages

import (
	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/ui"
	"testing"
)

func TestKitchenCatalogNavigation(t *testing.T) {
	k, story, err := KitchenStory()
	if err != nil {
		t.Fatal(err)
	}
	defer story.Close()
	key := func(code int) {
		t.Helper()
		if err := story.Control(ui.ControlInput{Kind: 5, Key: code}); err != nil {
			t.Fatal(err)
		}
	}
	k.Focus.Focus(k.Collapse, true)
	key(13)
	if !story.Model().Collapsed {
		t.Fatal("keyboard collapse")
	}
	key(9)
	titles := map[string]bool{}
	for i, link := range k.Menu {
		if i != 0 {
			key(1073741905)
		}
		title := link.Semantics().Name
		if titles[title] || !link.Semantics().Checked || story.Model().Page != title || k.Focus.Focused != link {
			t.Fatalf("navigation mismatch at %s", title)
		}
		titles[title] = true
		k.Focus.Root.Layout(ui.Rect{W: 1320, H: 924})
		if b := link.Root.Bounds; b.Y+b.H > 924 || b.W <= 0 {
			t.Fatalf("unreachable %s %v", title, b)
		}
		if i != 0 {
			for _, c := range k.Focus.Controls {
				if c == k.Dialog.Confirm || c == k.Dialog.Cancel {
					t.Fatal("modal leaked into tab order")
				}
			}
		}
	}
	key(1073741905)
	if story.Model().Page != "Gallery" {
		t.Fatal("navigation did not wrap")
	}
	key(1073741901)
	if story.Model().Page != "Agent actions" {
		t.Fatal("End did not reach last item")
	}
	key(1073741898)
	if k.Focus.Focused != k.Menu[0] {
		t.Fatal("Home did not return to gallery")
	}
}

func TestKitchenFeatureIndex(t *testing.T) {
	k, story, err := KitchenStory()
	if err != nil {
		t.Fatal(err)
	}
	defer story.Close()
	activate := func(label string) {
		t.Helper()
		for _, c := range k.Focus.Controls {
			if c.Semantics().Name == label {
				k.Focus.Focus(c, true)
				if err := story.Control(ui.ControlInput{Kind: 5, Key: 13}); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatalf("missing control %q", label)
	}
	activate("Feature index")
	entries, err := behavior.Catalogue()
	if err != nil || len(entries) == 0 {
		t.Fatalf("catalogue: %v", err)
	}
	for _, e := range entries {
		if !kitchenHasLabel(k.Focus.Root, e.SDK) {
			t.Fatalf("missing detail for %s", e.SDK)
		}
		if e.Status == "native-demonstration" {
			activate("Open example")
			if story.Model().Page == "Feature index" || !k.Focus.Focused.Semantics().Checked {
				t.Fatalf("broken example link for %s", e.SDK)
			}
			activate("Feature index")
		}
		activate("Next feature")
	}
	if !kitchenHasLabel(k.Focus.Root, entries[0].SDK) {
		t.Fatal("index did not wrap")
	}
	activate("Find a behavior")
	if err := story.Control(ui.ControlInput{Kind: 4, Text: "no-such-feature-99999"}); err != nil {
		t.Fatal(err)
	}
	if kitchenHasLabel(k.Focus.Root, "Open example") {
		t.Fatal("stale link after filtering")
	}
	activate("Clear search")
	if !kitchenHasLabel(k.Focus.Root, entries[0].SDK) {
		t.Fatal("clear did not restore index")
	}
}

func kitchenHasLabel(root *ui.Node, label string) bool {
	if root.Label == label {
		return true
	}
	for _, c := range root.Children {
		if kitchenHasLabel(c, label) {
			return true
		}
	}
	return false
}

func TestKitchenResetPreservesNavigationAndLab(t *testing.T) {
	m := defaults()
	m.Page = "Buttons"
	m.Collapsed = true
	m.Name = "Edited"
	m.Lab.Offset = 160
	after := changeSetting(m, PreferenceChange{field: resetForm}).Model()
	if after.Name != defaults().Name || after.Page != m.Page || !after.Collapsed || after.Lab != m.Lab {
		t.Fatalf("unexpected reset: %+v", after)
	}
}
