package behavior

import (
	"encoding/json"
	"errors"
	"testing"
)

type testPrimitiveState struct {
	Open  bool
	Count int
	Live  int
}

func TestPrimitiveSlotsActionsLifecycle(t *testing.T) {
	p, e := DefinePrimitive(PrimitiveDefinition[testPrimitiveState]{Name: "dialog", Slots: []SlotSpec[testPrimitiveState]{
		{Name: "root", Semantics: func(s testPrimitiveState) PartState { return OpenAttributes(s.Open) }, Select: func(s testPrimitiveState) any { return s.Count }, Live: func(s testPrimitiveState) any { return s.Live }},
		{Name: "content", Present: func(s testPrimitiveState) bool { return s.Open }, Direct: func(s testPrimitiveState) any { return s.Count }},
	}, Actions: []PrimitiveAction[testPrimitiveState]{{"open", func(s testPrimitiveState, _ json.RawMessage, _ ChangeDetails) (testPrimitiveState, error) {
		s.Open = true
		return s, nil
	}}}})
	if e != nil {
		t.Fatal(e)
	}
	var updates []SlotUpdate
	stop, e := p.WatchSlot("root", func(u SlotUpdate) { updates = append(updates, u) })
	if e != nil {
		t.Fatal(e)
	}
	if e = p.Act("open", nil, WithSource(SourceKeyboard, "activate")); e != nil {
		t.Fatal(e)
	}
	if len(updates) != 1 || !updates[0].RenderChanged || !p.State().Open {
		t.Fatal(updates)
	}
	cleanup := 0
	detach, e := p.BindPart("content", "a", 42, func() { cleanup++ })
	if e != nil || len(p.Elements()) != 1 {
		t.Fatal(e)
	}
	v := p.State()
	v.Live = 1
	p.Set(v)
	if len(updates) != 2 || updates[1].RenderChanged || !updates[1].LiveChanged {
		t.Fatal(updates)
	}
	v.Open = false
	p.Set(v)
	detach()
	if cleanup != 1 || len(p.Elements()) != 0 {
		t.Fatal("cleanup", cleanup)
	}
	stop()
	v.Count++
	p.Set(v)
	if len(updates) != 3 {
		t.Fatal(updates)
	}
	p.Dispose()
	if !errors.Is(p.Act("open", nil, ChangeDetails{}), ErrDisposed) {
		t.Fatal("disposed")
	}
	if IDPart("a/b") == IDPart("a-b") || !CheckedAttributes(false, true).Mixed {
		t.Fatal("semantic helpers")
	}
}
