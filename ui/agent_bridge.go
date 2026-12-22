package ui

import (
	"encoding/json"
	"errors"
	"github.com/Maxiviper117/voa/behavior"
	"strings"
)

// RegisterAgentActivation exposes exactly one optional capability. The Agent's
// policy still governs every invocation. No network transport or OS automation.
// Sensitive controls can expose action names without names or current values.
func RegisterAgentActivation(s *Scope, a *behavior.Agent, f *FocusScope, id string, c *Control, sensitive bool) (func(), error) {
	if s == nil || a == nil || f == nil || c == nil || c.activate == nil {
		return nil, errors.New("missing agent registration")
	}
	role := c.Semantics().Role
	if role == "slider" || role == "textbox" {
		return nil, errors.New("value controls require explicit typed actions")
	}
	action := "activate"
	if role == "checkbox" || role == "switch" {
		action = "toggle"
	}
	read := func() behavior.AgentState {
		v := c.Semantics()
		root, _ := f.active()
		return behavior.AgentState{Label: v.Name, Role: v.Role, Visible: contains(root, c.Root), Disabled: v.Disabled, Sensitive: sensitive, Values: map[string]any{"checked": v.Checked, "mixed": v.Indeterminate, "expanded": v.Expanded, "value": v.Value, "controlRevision": c.revision, "scopeRevision": f.revision}}
	}
	detach, e := a.Register(behavior.AgentComponent{ID: id, Read: read, Actions: []behavior.AgentAction{{Name: action, Description: "Activate this enabled visible control", Validate: func(args json.RawMessage) error {
		if strings.TrimSpace(string(args)) != "null" {
			return behavior.ErrAgentInvalid
		}
		return nil
	}, Handle: func(_ json.RawMessage, d behavior.ChangeDetails) error {
		root, _ := f.active()
		if !contains(root, c.Root) || c.state.Disabled {
			return behavior.ErrAgentDisabled
		}
		if !c.activateFrom(d) {
			return behavior.ErrAgentDenied
		}
		return nil
	}}}})
	if e != nil {
		return nil, e
	}
	s.OnDispose(detach)
	return detach, nil
}
