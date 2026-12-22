package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/ui"
	"log"
	"os"
	"path/filepath"
)

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func check(ok bool, detail string) {
	if !ok {
		log.Fatal(detail)
	}
}
func main() {
	out := flag.String("capture", "", "capture and exercise")
	flag.Parse()
	rt := ui.NewRuntime()
	s := rt.Scope()
	defer s.Dispose()
	ctl := []*ui.Control{}
	add := func(c *ui.Control) *ui.Node { ctl = append(ctl, c); return c.Root }
	outline := ui.ControlOptions{Styles: ui.Styles{Instance: ui.Classes{"root": "bg-white border-zinc-300 text-zinc-950 hover:bg-zinc-100"}}}
	title := func(v string) *ui.Node { return ui.Text(v, "text-lg font-semibold text-zinc-950") }
	note := func(v string) *ui.Node { return ui.Text(v, "text-sm text-zinc-500") }
	row := func(v ...*ui.Node) *ui.Node { return ui.Box("flex-row gap-2 items-center", v...) }
	card := func(t, d string, children ...*ui.Node) *ui.Node {
		return ui.Box("flex-1 bg-white rounded-xl border border-zinc-200 p-5 gap-3", append([]*ui.Node{title(t), note(d)}, children...)...)
	}
	selected := s.State("")
	items := []behavior.ListOption{{ID: "alpha", Label: "Alpha project"}, {ID: "atlas", Label: "Atlas renderer"}, {ID: "canvas", Label: "Canvas editor"}, {ID: "motion", Label: "Motion engine"}, {ID: "archive", Label: "Archived project", Disabled: true}}
	p, e := ui.NewSearchPicker(s, "Search projects", items, selected, nil)
	must(e)
	ctl = append(ctl, p.Controls...)
	picked := s.LiveText(s.Format(selected, func(v string) string {
		if v == "" {
			return "No selection"
		}
		return "Selected: " + v
	}), "text-sm font-mono text-zinc-600")
	cmdValue := s.State("")
	commands := []behavior.ListOption{{ID: "new", Label: "New workspace"}, {ID: "open", Label: "Open project"}, {ID: "settings", Label: "Settings"}, {ID: "theme", Label: "Change theme"}, {ID: "help", Label: "Help & shortcuts"}}
	cmd, e := ui.NewSearchPicker(s, "Find command", commands, cmdValue, nil)
	must(e)
	ctl = append(ctl, cmd.Controls...)
	cmdStatus := s.LiveText(s.Format(cmdValue, func(v string) string {
		if v == "" {
			return "No command selected"
		}
		return "Command: " + v
	}), "text-sm font-mono text-zinc-600")
	// A genuine window of measured rows; only visible/overscan nodes are mounted.
	vr := make([]behavior.VirtualRow, 1000)
	for i := range vr {
		vr[i] = behavior.VirtualRow{Key: fmt.Sprintf("item-%04d", i+1), Size: 32}
	}
	virtual, e := behavior.NewVirtualizer(vr, 0)
	must(e)
	offset := s.State(0.0)
	list := ui.Box("gap-0")
	rangeText := ui.Text("", "text-xs font-mono text-zinc-500")
	mounted := 0
	s.Effect(func(r ui.Read) {
		window := virtual.Window(offset.Get(r), 160)
		list.Children = nil
		for _, v := range window.Items {
			bg := "bg-white"
			if v.Index%2 == 0 {
				bg = "bg-zinc-50"
			}
			list.Children = append(list.Children, ui.Box("h-8 "+bg+" px-2 flex-row items-center justify-between", ui.Text(v.Key, "text-sm text-zinc-950"), ui.Text(fmt.Sprintf("%04d", v.Index+1), "text-xs font-mono text-zinc-500")))
		}
		mounted = len(window.Items)
		rangeText.Label = fmt.Sprintf("Rows %d–%d / 1,000 · %d mounted", window.Start+1, window.End, mounted)
	})
	next := ui.ActionButton(s, "Next 5", func() { offset.Set(min(virtual.Total()-160, offset.Peek()+160)) }, outline)
	prev := ui.ActionButton(s, "Previous", func() { offset.Set(max(0, offset.Peek()-160)) }, outline)
	jump := ui.ActionButton(s, "Jump 500", func() {
		if x, ok := virtual.ScrollTo("item-0500", offset.Peek(), 160); ok {
			offset.Set(x)
		}
	}, outline)
	// Shared reorder model, applied on drop, not an index-bound callback.
	reorder, e := behavior.NewReorder([]string{"Design", "Build", "Review", "Ship"})
	must(e)
	orderBox := ui.Box("gap-1")
	orderStatus := ui.Text("", "text-xs font-mono text-zinc-500")
	updateOrder := func() {
		orderBox.Children = nil
		for i, v := range reorder.Rows() {
			orderBox.Children = append(orderBox.Children, ui.Box("h-8 bg-zinc-50 px-3 flex-row items-center justify-between rounded-md", ui.Text(v, "text-sm text-zinc-950"), ui.Text(fmt.Sprintf("%d", i+1), "text-xs text-zinc-500")))
		}
	}
	updateOrder()
	orderStatus.Label = "Ready"
	move := ui.ActionButton(s, "Move Build down", func() {
		if reorder.Grab("Build") {
			reorder.Step(1)
			reorder.Drop()
			updateOrder()
			orderStatus.Label = "Committed stable-key reorder"
		}
	}, outline)
	// Explicit local agent registration; this does not open a listener or run a model.
	notify := s.State(false)
	allow := s.State(true)
	origin := s.State("No activation")
	checkbox := ui.Checkbox(s, "Notifications", notify, ui.ControlOptions{BeforeAction: func(d *behavior.ChangeDetails) { origin.Set(string(d.Source) + ": " + d.Reason) }})
	permit := ui.Switch(s, "Allow demo toggle", allow, ui.ControlOptions{})
	a := behavior.NewAgent(func(req behavior.AgentRequest, snap behavior.AgentSnapshot) bool {
		return allow.Peek() && req.Ref.ID == "notifications" && req.Action == "toggle"
	})
	var f *ui.FocusScope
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
	root := ui.Box("bg-zinc-50 p-6 gap-4", ui.Box("flex-row items-center justify-between", ui.Box("gap-1", ui.Text("Voa behavior lab", "text-3xl font-semibold text-zinc-950"), note("Reusable Go controllers, real native event handling")), ui.Box("bg-white border border-zinc-200 rounded-full px-3 py-2", ui.Text("HEADLESS CORE / SDL RENDERING", "text-xs font-mono text-zinc-600"))),
		ui.Box("flex-row gap-4",
			card("Project picker", "Type to filter, arrows to highlight, Enter to commit.", p.Root, picked),
			card("Command palette", "Different UI; same list and selection engine.", cmd.Root, cmdStatus)),
		ui.Box("flex-row gap-4",
			card("Virtual list", "1,000 logical rows; only the visible window is mounted.", row(add(prev), add(next), add(jump)), rangeText, list),
			card("Reorder & semantic actions", "Stable keys and approved, typed activation.", orderBox, row(add(move), orderStatus), add(checkbox), add(permit), row(add(agentButton), s.LiveText(origin, "text-xs font-mono text-zinc-600")), s.LiveText(agentStatus, "text-xs text-zinc-500"))))
	f = ui.NewFocusScope(root, ctl...)
	_, e = ui.RegisterAgentActivation(s, a, f, "notifications", checkbox, false)
	must(e)
	w, e := ui.OpenBackend("Voa — Behavior lab", 1320, 1040, true)
	must(e)
	defer w.Close()
	atlas, e := ui.NewAtlasRenderer(w)
	must(e)
	defer atlas.Close()
	frame := func(path string) { _, err := atlas.Frame(root, true, path); must(err) }
	frame("")
	if *out == "" {
		for {
			event := w.PollControl(100)
			if event.Kind == 1 {
				return
			}
			if f.Handle(event) {
				frame("")
			}
		}
	}
	must(os.MkdirAll(*out, 0755))
	frame(filepath.Join(*out, "behavior-lab.png"))
	event := func(v ui.ControlInput) { n, e := w.InjectControl(v); must(e); f.Handle(n); frame("") }
	click := func(n *ui.Node) { r := n.Bounds; event(ui.ControlInput{Kind: 2, X: r.X + r.W/2, Y: r.Y + r.H/2}) }
	click(p.Input.Root)
	event(ui.ControlInput{Kind: 4, Text: "atl"})
	check(p.ResultCount() == 1 && p.Highlighted() == "atlas", "fuzzy search")
	event(ui.ControlInput{Kind: 5, Key: 13})
	check(selected.Peek() == "atlas", "shared selection")
	click(cmd.Input.Root)
	event(ui.ControlInput{Kind: 4, Text: "theme"})
	event(ui.ControlInput{Kind: 5, Key: 13})
	check(cmdValue.Peek() == "theme", "second picker same engine")
	click(next.Root)
	check(offset.Peek() == 160 && mounted == 5, "virtual window")
	click(jump.Root)
	check(offset.Peek() > 10000 && mounted == 5, "virtual jump")
	click(move.Root)
	check(reorder.Rows()[2] == "Build", "keyed reorder")
	stale, _ := a.Query("Notifications")
	click(checkbox.Root)
	check(notify.Peek() && origin.Peek() == "pointer: pointer", "native source")
	_, e = a.Act(behavior.AgentRequest{Ref: stale[0].Ref, Action: "toggle"})
	check(errors.Is(e, behavior.ErrAgentStale) && notify.Peek(), "old ref rejected")
	click(agentButton.Root)
	check(!notify.Peek() && origin.Peek() == "agent: toggle", "same action agent source")
	click(permit.Root)
	click(agentButton.Root)
	check(!notify.Peek() && agentStatus.Peek() == "Denied · no change", "policy denial no state change")
	frame(filepath.Join(*out, "behavior-lab-tested.png"))
	fmt.Println("native behavior integration passed: 2 search pickers, virtual window, reorder, same-action agent, stale rejection and policy denial")
}
