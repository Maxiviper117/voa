package behavior

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestAgentDenyStaleDisabledAndRedact(t *testing.T) {
	value := false
	disabled := false
	visible := true
	allowed := false
	called := 0
	a := NewAgent(func(req AgentRequest, s AgentSnapshot) bool { return allowed })
	c := AgentComponent{ID: "task", Read: func() AgentState {
		return AgentState{Label: "Task", Role: "checkbox", Visible: visible, Disabled: disabled, Values: map[string]any{"checked": value, "secret": "private"}, SensitiveKeys: []string{"secret"}}
	}, Actions: []AgentAction{{Name: "toggle", Validate: func(b json.RawMessage) error {
		if string(b) != "null" {
			return ErrAgentInvalid
		}
		return nil
	}, Handle: func(_ json.RawMessage, d ChangeDetails) error {
		if d.Source != SourceAgent {
			t.Fatal(d)
		}
		called++
		value = !value
		return nil
	}}}}
	detach, e := a.Register(c)
	if e != nil {
		t.Fatal(e)
	}
	snaps, e := a.Query("checkbox")
	if e != nil || len(snaps) != 1 {
		t.Fatal(snaps, e)
	}
	snap := snaps[0]
	if _, ok := snap.Values["secret"]; ok {
		t.Fatal("secret exposed")
	}
	req := AgentRequest{Ref: snap.Ref, Action: "toggle"}
	if _, e = a.Act(req); !errors.Is(e, ErrAgentDenied) || called != 0 {
		t.Fatal(e)
	}
	allowed = true
	if _, e = a.Act(AgentRequest{Ref: snap.Ref, Action: "toggle", Args: json.RawMessage("1")}); !errors.Is(e, ErrAgentInvalid) {
		t.Fatal(e)
	}
	out, e := a.Act(req)
	if e != nil || !value || called != 1 || out.Ref.Revision <= snap.Ref.Revision {
		t.Fatal(out, e)
	}
	if _, e = a.Act(req); !errors.Is(e, ErrAgentStale) || called != 1 {
		t.Fatal(e)
	}
	disabled = true
	snaps, _ = a.Snapshot()
	if _, e = a.Act(AgentRequest{Ref: snaps[0].Ref, Action: "toggle"}); !errors.Is(e, ErrAgentDisabled) {
		t.Fatal(e)
	}
	disabled = false
	visible = false
	snaps, _ = a.Snapshot()
	if len(snaps) != 0 {
		t.Fatal("hidden")
	}
	visible = true
	detach()
	detach2, e := a.Register(c)
	if e != nil {
		t.Fatal(e)
	}
	detach()
	if _, e = a.Act(AgentRequest{Ref: out.Ref, Action: "toggle"}); !errors.Is(e, ErrAgentStale) {
		t.Fatal(e)
	}
	snaps, _ = a.Snapshot()
	if len(snaps) != 1 || snaps[0].Ref.Incarnation == snap.Ref.Incarnation {
		t.Fatal(snaps)
	}
	detach2()
	if len(a.History()) != 1 || len(AgentTools()) != 3 {
		t.Fatal(a.History())
	}
}
func TestAgentPolicyChangesStateAndInvocationError(t *testing.T) {
	state := false
	calls := 0
	a := NewAgent(func(_ AgentRequest, _ AgentSnapshot) bool { state = true; return true })
	_, e := a.Register(AgentComponent{ID: "a", Read: func() AgentState {
		return AgentState{Visible: true, Sensitive: true, Label: "secret", Values: map[string]any{"state": state}}
	}, Actions: []AgentAction{{Name: "do", Validate: func(json.RawMessage) error { return nil }, Handle: func(json.RawMessage, ChangeDetails) error { calls++; return nil }}}})
	if e != nil {
		t.Fatal(e)
	}
	s, _ := a.Snapshot()
	if s[0].Label != "[redacted]" || len(s[0].Values) != 0 {
		t.Fatal(s)
	}
	if _, e = a.Act(AgentRequest{Ref: s[0].Ref, Action: "do"}); !errors.Is(e, ErrAgentStale) || calls != 0 {
		t.Fatal(e, calls)
	}
	b := NewAgent(func(AgentRequest, AgentSnapshot) bool { return true })
	b.Register(AgentComponent{ID: "b", Read: func() AgentState { return AgentState{Visible: true} }, Actions: []AgentAction{{Name: "do", Validate: func(json.RawMessage) error { return nil }, Handle: func(json.RawMessage, ChangeDetails) error { return errors.New("unsafe detail") }}}})
	s, _ = b.Snapshot()
	req := AgentRequest{Ref: s[0].Ref, Action: "do"}
	if _, e = b.Act(req); !errors.Is(e, ErrAgentFailed) {
		t.Fatal(e)
	}
	if _, e = b.Act(req); !errors.Is(e, ErrAgentStale) {
		t.Fatal(e)
	}
	if b.History()[0].Outcome != "outcome_unknown" {
		t.Fatal(b.History())
	}
}
