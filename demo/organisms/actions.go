package organisms

import (
	"encoding/json"
	"fmt"
	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/ui"
)

// Actions combines a keyed reorder example with a policy-gated activation.
type Actions struct {
	Panel
	Reorder, Activation            Panel
	Order                          *ui.Signal[[4]string]
	Agent                          *behavior.Agent
	Move, Checkbox, Permit, Invoke *ui.Control
	Notify                         *ui.Signal[bool]
	Origin, Status                 *ui.Signal[string]
}

// NewActions builds the controls. Register the agent after composing the page.
func NewActions(s *ui.Scope, notify, allow *ui.Signal[bool], order *ui.Signal[[4]string], moveDown func()) (Actions, error) {
	var p Actions
	outline := molecules.Outline()
	orderBox := ui.Box("gap-1")
	orderStatus := atoms.Mono("Ready")
	s.Effect(func(r ui.Read) {
		orderBox.Children = nil
		for i, v := range order.Get(r) {
			orderBox.Children = append(orderBox.Children,
				ui.Box("h-8 bg-zinc-50 px-3 flex-row items-center justify-between rounded-md",
					ui.Text(v, "text-sm text-zinc-950"),
					ui.Text(fmt.Sprintf("%d", i+1), "text-xs text-zinc-500")))
		}
	})
	move := ui.ActionButton(s, "Move Build down", func() { moveDown(); orderStatus.Label = "Committed stable-key reorder" }, outline)
	origin := s.State("No activation")
	checkbox := ui.Checkbox(s, "Notifications", notify, ui.ControlOptions{BeforeAction: func(d *behavior.ChangeDetails) { origin.Set(string(d.Source) + ": " + d.Reason) }})
	permit := ui.Switch(s, "Allow demo toggle", allow, ui.ControlOptions{})
	a := behavior.NewAgent(func(req behavior.AgentRequest, snap behavior.AgentSnapshot) bool {
		return allow.Peek() && req.Ref.ID == "notifications" && req.Action == "toggle"
	})

	agentStatus := s.State("Opt-in only · no network")
	runAgent := func() {
		snaps, e := a.Query("Notifications")
		if e != nil || len(snaps) != 1 {
			agentStatus.Set("Unavailable")
			return
		}
		_, e = a.Act(behavior.AgentRequest{Ref: snaps[0].Ref, Action: "toggle", Args: json.RawMessage("null")})
		if e != nil {
			agentStatus.Set("Denied · no change")
		} else {
			agentStatus.Set("Applied through shared control")
		}
	}
	agentButton := ui.ActionButton(s, "Agent toggle", runAgent, ui.ControlOptions{})

	p.Order, p.Agent = order, a
	p.Move, p.Checkbox, p.Permit, p.Invoke = move, checkbox, permit, agentButton
	p.Notify, p.Origin, p.Status = notify, origin, agentStatus
	orderRow := molecules.Row("gap-2", p.add(move), orderStatus)
	activation := []*ui.Node{p.add(checkbox), p.add(permit), molecules.Row("gap-2", p.add(agentButton), s.LiveText(origin, "text-xs font-mono text-zinc-600")), s.LiveText(agentStatus, "text-xs text-zinc-500")}
	p.Reorder = Panel{Root: molecules.Card("gap-3", "Build pipeline", "Stable keys survive a move.", orderBox, orderRow), Controls: []*ui.Control{move}}
	p.Activation = Panel{Root: molecules.Card("gap-3", "Permission policy", "The agent uses the same checkbox as the pointer.", activation...), Controls: []*ui.Control{checkbox, permit, agentButton}}
	p.Root = molecules.Card("gap-3", "Reorder & semantic actions", "Stable keys and approved, typed activation.", append([]*ui.Node{orderBox, orderRow}, activation...)...)
	return p, nil
}
