package behavior

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// AgentRef identifies one registration and revision so stale requests can be rejected.
type AgentRef struct {
	ID          string `json:"id"`
	Incarnation uint64 `json:"incarnation"`
	Revision    uint64 `json:"revision"`
}

// AgentState describes the component state read by the agent on the app thread.
type AgentState struct {
	Label, Role       string
	Visible, Disabled bool
	Values            map[string]any
	// SensitiveKeys redact entire top-level fields, including their nested contents.
	SensitiveKeys []string
	// Sensitive redacts all values and label; role and action names remain public.
	Sensitive bool
}

// AgentAction pairs an operation with its argument validation and handler.
type AgentAction struct {
	Name, Description string
	// A pure validation function validates and limits argument shape and size.
	Validate func(json.RawMessage) error
	// Handle uses the same application reducer as native input; never executes
	// an arbitrary command or evaluates untrusted code.
	Handle func(json.RawMessage, ChangeDetails) error
}

// AgentComponent opts a named component into inspection and action dispatch.
type AgentComponent struct {
	ID      string
	Read    func() AgentState
	Actions []AgentAction
}

// AgentActionInfo describes an available operation without exposing its handler.
type AgentActionInfo struct{ Name, Description string }

// AgentSnapshot captures a visible component's reference, state and available actions.
type AgentSnapshot struct {
	Ref         AgentRef
	Label, Role string
	Disabled    bool
	Values      map[string]any
	Actions     []AgentActionInfo
}

// AgentRequest targets an action at a specific component revision.
type AgentRequest struct {
	Ref    AgentRef
	Action string
	Args   json.RawMessage
}

// AgentPolicy decides whether a request may act on the supplied snapshot.
type AgentPolicy func(AgentRequest, AgentSnapshot) bool
type agentEntry struct {
	component             AgentComponent
	incarnation, revision uint64
	fingerprint           [32]byte
	initialized, busy     bool
}

// Agent maintains the app's registry of inspectable components.
// Keep the registry on the app thread. Registration does not expose a transport.
type Agent struct {
	entries map[string]*agentEntry
	epochs  map[string]uint64
	policy  AgentPolicy
	history []HistoryEntry
}

// Agent errors distinguish policy denial, stale targets, disabled controls, invalid input and handler failure.
var (
	ErrAgentDenied   = errors.New("agent action denied")
	ErrAgentStale    = errors.New("stale agent reference")
	ErrAgentDisabled = errors.New("agent target disabled or hidden")
	ErrAgentInvalid  = errors.New("invalid agent action arguments")
	ErrAgentFailed   = errors.New("agent action failed; effects must be checked")
)

// NewAgent creates an empty registry with the supplied authorization policy.
func NewAgent(policy AgentPolicy) *Agent {
	return &Agent{entries: map[string]*agentEntry{}, epochs: map[string]uint64{}, policy: policy}
}

// Register adds a component and returns a function that removes its registration.
func (a *Agent) Register(c AgentComponent) (func(), error) {
	if c.ID == "" || c.Read == nil {
		return nil, errors.New("invalid component")
	}
	if a.entries[c.ID] != nil {
		return nil, errors.New("duplicate component ID")
	}
	n := map[string]bool{}
	for _, act := range c.Actions {
		if act.Name == "" || n[act.Name] || act.Handle == nil || act.Validate == nil {
			return nil, errors.New("invalid or duplicate action")
		}
		n[act.Name] = true
	}
	a.epochs[c.ID]++
	c.Actions = append([]AgentAction(nil), c.Actions...)
	e := &agentEntry{component: c, incarnation: a.epochs[c.ID], revision: 1}
	a.entries[c.ID] = e
	return func() {
		if a.entries[c.ID] == e {
			delete(a.entries, c.ID)
		}
	}, nil
}
func cloneMap(v map[string]any) (map[string]any, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var result map[string]any
	err = json.Unmarshal(b, &result)
	return result, err
}
func (a *Agent) read(e *agentEntry) (AgentSnapshot, bool, error) {
	s := e.component.Read()
	b, err := json.Marshal(s)
	if err != nil {
		return AgentSnapshot{}, false, err
	}
	fp := sha256.Sum256(b)
	if e.initialized && fp != e.fingerprint {
		e.revision++
	}
	e.initialized = true
	e.fingerprint = fp
	snap := AgentSnapshot{Ref: AgentRef{e.component.ID, e.incarnation, e.revision}, Role: s.Role, Label: s.Label, Disabled: s.Disabled}
	if s.Sensitive {
		snap.Label = "[redacted]"
	} else {
		vals, err := cloneMap(s.Values)
		if err != nil {
			return AgentSnapshot{}, false, err
		}
		for _, k := range s.SensitiveKeys {
			delete(vals, k)
		}
		snap.Values = vals
	}
	if s.Visible && !s.Disabled {
		for _, act := range e.component.Actions {
			snap.Actions = append(snap.Actions, AgentActionInfo{Name: act.Name, Description: act.Description})
		}
	}
	return snap, s.Visible, nil
}

// Snapshot reads the visible components and their current revisions.
func (a *Agent) Snapshot() ([]AgentSnapshot, error) {
	ids := make([]string, 0, len(a.entries))
	for id := range a.entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]AgentSnapshot, 0, len(ids))
	for _, id := range ids {
		s, show, err := a.read(a.entries[id])
		if err != nil {
			return nil, err
		}
		if show {
			out = append(out, s)
		}
	}
	return out, nil
}

// Query filters visible snapshots by label or role.
func (a *Agent) Query(labelOrRole string) ([]AgentSnapshot, error) {
	all, err := a.Snapshot()
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(strings.TrimSpace(labelOrRole))
	out := make([]AgentSnapshot, 0)
	for _, s := range all {
		if q == "" || strings.Contains(strings.ToLower(s.Label), q) || strings.EqualFold(s.Role, q) {
			out = append(out, s)
		}
	}
	return out, nil
}

// Touch invalidates outstanding references after a component changes.
func (a *Agent) Touch(id string) bool {
	e := a.entries[id]
	if e == nil {
		return false
	}
	e.revision++
	return true
}

// Act checks the target revision, permissions and arguments before invoking the handler.
func (a *Agent) Act(req AgentRequest) (AgentSnapshot, error) {
	e := a.entries[req.Ref.ID]
	if e == nil || e.incarnation != req.Ref.Incarnation || e.busy {
		return AgentSnapshot{}, ErrAgentStale
	}
	snap, visible, err := a.read(e)
	if err != nil {
		return AgentSnapshot{}, ErrAgentInvalid
	}
	if req.Ref != snap.Ref {
		return AgentSnapshot{}, ErrAgentStale
	}
	if !visible || snap.Disabled {
		return AgentSnapshot{}, ErrAgentDisabled
	}
	var action *AgentAction
	for i := range e.component.Actions {
		if e.component.Actions[i].Name == req.Action {
			action = &e.component.Actions[i]
			break
		}
	}
	if action == nil {
		return AgentSnapshot{}, ErrAgentDenied
	}
	if a.policy == nil {
		return AgentSnapshot{}, ErrAgentDenied
	}
	if len(req.Args) == 0 {
		req.Args = json.RawMessage("null")
	}
	if len(req.Args) > 64*1024 || !json.Valid(req.Args) {
		return AgentSnapshot{}, ErrAgentInvalid
	}
	req.Args = append(json.RawMessage(nil), req.Args...)
	// Hold the per-target execution lock through policy and handling.
	e.busy = true
	defer func() { e.busy = false }()
	if action.Validate(append(json.RawMessage(nil), req.Args...)) != nil {
		return AgentSnapshot{}, ErrAgentInvalid
	}
	approvalSnap, _, err := a.read(e)
	if err != nil || approvalSnap.Ref != snap.Ref {
		return AgentSnapshot{}, ErrAgentStale
	}
	approvedReq := req
	approvedReq.Args = append(json.RawMessage(nil), req.Args...)
	if !a.policy(approvedReq, approvalSnap) {
		return AgentSnapshot{}, ErrAgentDenied
	}
	if a.entries[req.Ref.ID] != e {
		return AgentSnapshot{}, ErrAgentStale
	}
	again, visible, err := a.read(e)
	if err != nil || again.Ref != req.Ref {
		return AgentSnapshot{}, ErrAgentStale
	}
	if !visible || again.Disabled {
		return AgentSnapshot{}, ErrAgentDisabled
	}
	details := WithSource(SourceAgent, req.Action)
	// An invocation advances the revision even when state is unchanged or the
	// handler returns an error, so retrying the old reference cannot replay it.
	e.revision++
	handled := action.Handle(req.Args, details)
	status := "applied"
	if handled != nil {
		status = "outcome_unknown"
	}
	a.history = append(a.history, HistoryEntry{Ref: req.Ref, Action: req.Action, Source: SourceAgent, Outcome: status})
	if handled != nil {
		return AgentSnapshot{}, ErrAgentFailed
	}
	if a.entries[req.Ref.ID] != e {
		return AgentSnapshot{}, nil
	}
	result, visible, err := a.read(e)
	if err != nil {
		return AgentSnapshot{}, ErrAgentFailed
	}
	if !visible {
		return AgentSnapshot{}, nil
	}
	return result, nil
}

// HistoryEntry records the target and outcome of an agent action.
type HistoryEntry struct {
	Ref     AgentRef
	Action  string
	Source  InputSource
	Outcome string
}

// History returns a copy of the action log in execution order.
func (a *Agent) History() []HistoryEntry { return append([]HistoryEntry(nil), a.history...) }

// DescribeEntry formats an action outcome for a human-readable log.
func DescribeEntry(e HistoryEntry) string {
	return fmt.Sprintf("%s %s (%s)", e.Source, e.Action, e.Outcome)
}

// AgentTool describes one operation a host can expose to an agent.
type AgentTool struct{ Name, Description string }

// AgentTools lists the supported inspection and action operations.
func AgentTools() []AgentTool {
	return []AgentTool{{"snapshot", "Read currently visible opted-in components"}, {"query", "Find visible components by label or role"}, {"act", "Request an explicitly registered component action"}}
}

// AgentToolset groups the registry's snapshot, query and action functions.
type AgentToolset struct {
	Snapshot func() ([]AgentSnapshot, error)
	Query    func(string) ([]AgentSnapshot, error)
	Act      func(AgentRequest) (AgentSnapshot, error)
}

// RegisterTools binds the tool functions to this registry and its policy.
func (a *Agent) RegisterTools() AgentToolset { return AgentToolset{a.Snapshot, a.Query, a.Act} }
