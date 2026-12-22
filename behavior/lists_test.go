package behavior

import (
	"fmt"
	"testing"
)

func TestListboxKeysAndFilter(t *testing.T) {
	l, e := NewListbox([]ListOption{{ID: "a", Label: "Alpha"}, {ID: "b", Label: "Beta", Disabled: true}, {ID: "g", Label: "Gamma"}, {ID: "h", Label: "Hidden", Hidden: true}})
	if e != nil || l.Highlighted() != "a" {
		t.Fatal(l, e)
	}
	if l.Move(1, true) != "g" || l.Move(1, true) != "a" || l.End() != "g" {
		t.Fatal("focus wrap")
	}
	if e := l.SetOptions([]ListOption{{ID: "g", Label: "Gamma"}, {ID: "a", Label: "Alpha"}, {ID: "b", Label: "Beta", Disabled: true}}); e != nil || l.Highlighted() != "g" {
		t.Fatal("stable key", e)
	}
	l.SetQuery("alp")
	if l.Highlighted() != "a" || len(l.Visible()) != 1 {
		t.Fatal(l.Visible())
	}
	l.SetQuery("bet")
	if l.Highlighted() != "" {
		t.Fatal("disabled highlight")
	}
	if _, ok := l.Choose(); ok {
		t.Fatal("disabled chosen")
	}
	if e := l.SetOptions([]ListOption{{ID: "a"}, {ID: "a"}}); e == nil {
		t.Fatal("duplicate")
	}
	l.SetQuery("")
	l.Home()
	if opt, ok := l.Choose(); !ok || opt.ID != "g" {
		t.Fatal(opt, ok)
	}
}
func TestVariableVirtualizer(t *testing.T) {
	v, e := NewVirtualizer([]VirtualRow{{"a", 10}, {"b", 20}, {"c", 30}, {"d", 40}}, 1)
	if e != nil {
		t.Fatal(e)
	}
	w := v.Window(12, 20)
	if w.Start != 0 || w.End != 4 || w.Items[2].Offset != 30 || w.Items[3].Size != 40 || w.Total != 100 {
		t.Fatal(w)
	}
	if off, ok := v.ScrollTo("d", 12, 20); !ok || off != 60 {
		t.Fatal(off, ok)
	}
	if off, ok := (ScrollPicker{v}).Snap("c", 20); !ok || off != 35 {
		t.Fatal(off, ok)
	}
	if i, ok := (ScrollPicker{v}).Pick(35, 20); !ok || i.Key != "c" {
		t.Fatal(i, ok)
	}
	if err := v.SetRows([]VirtualRow{{"a", 0}}); err == nil || v.Total() != 100 {
		t.Fatal("invalid mutated")
	}
}
func TestBottomAndInlineEdit(t *testing.T) {
	b := NewStickToBottom(3)
	if b.ContentChanged(0, 100, 20) != 80 {
		t.Fatal("initial")
	}
	b.OnScroll(40, 100, 20)
	if b.ContentChanged(40, 120, 20) != 40 {
		t.Fatal("reader offset")
	}
	b.OnScroll(98, 120, 20)
	if b.ContentChanged(98, 140, 20) != 120 {
		t.Fatal("follow")
	}
	ed := NewInlineEdit("old")
	ed.Begin()
	ed.SetDraft("new")
	if _, e := ed.Commit(func(string) error { return fmt.Errorf("no") }); e == nil || ed.Value() != "old" || !ed.Editing() {
		t.Fatal("validation")
	}
	ed.SetValue("external")
	if _, e := ed.Commit(nil); e == nil {
		t.Fatal("lost update")
	}
	ed.Cancel()
	if ed.Draft() != "external" {
		t.Fatal("cancel")
	}
	ed.Begin()
	ed.SetDraft("next")
	if v, e := ed.Commit(nil); e != nil || v != "next" {
		t.Fatal(v, e)
	}
}
