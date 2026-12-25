package main

import (
	"context"
	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/demo/pages"

	"errors"
	"flag"
	"fmt"
	"github.com/Maxiviper117/voa/behavior"
	engine "github.com/Maxiviper117/voa/internal/render"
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
	if *out == "" {
		must(app.Run(context.Background(), pages.NewBehaviorLab()))
		return
	}
	page, story, e := pages.BehaviorStory()
	must(e)
	defer story.Close()
	f := page.Focus
	w, e := ui.OpenBackend("Voa — Behavior lab", 1320, 1040, true)
	must(e)
	defer w.Close()
	atlas, e := ui.NewAtlasRenderer(w)
	must(e)
	defer atlas.Close()
	frame := func(path string) {
		_, err := engine.AwaitFixtureFrame(w, func() (ui.AtlasStats, error) { return atlas.Frame(f.Root, true, path) })
		must(err)
	}
	frame("")
	must(os.MkdirAll(*out, 0755))
	frame(filepath.Join(*out, "behavior-lab.png"))
	event := func(v ui.ControlInput) { n, e := w.InjectControl(v); must(e); must(story.Control(n)); frame("") }
	click := func(n *ui.Node) { r := n.Bounds; event(ui.ControlInput{Kind: 2, X: r.X + r.W/2, Y: r.Y + r.H/2}) }
	click(page.Projects.Search.Input.Root)
	event(ui.ControlInput{Kind: 4, Text: "atl"})
	check(page.Projects.Search.ResultCount() == 1 && page.Projects.Search.Highlighted() == "atlas", "fuzzy search")
	event(ui.ControlInput{Kind: 5, Key: 13})
	check(page.Projects.Search.Selected.Peek() == "atlas", "shared selection")
	click(page.Commands.Search.Input.Root)
	event(ui.ControlInput{Kind: 4, Text: "theme"})
	event(ui.ControlInput{Kind: 5, Key: 13})
	check(page.Commands.Search.Selected.Peek() == "theme", "second picker same engine")
	click(page.Virtual.Next.Root)
	check(page.Virtual.Offset.Peek() == 160 && len(page.Virtual.List.Children) == 5, "virtual window")
	click(page.Virtual.Jump.Root)
	check(page.Virtual.Offset.Peek() > 10000 && len(page.Virtual.List.Children) == 5, "virtual jump")
	click(page.Actions.Move.Root)
	check(story.Model().Order[2] == "Build", "keyed reorder")
	stale, _ := page.Actions.Agent.Query("Notifications")
	click(page.Actions.Checkbox.Root)
	check(page.Actions.Notify.Peek() && page.Actions.Origin.Peek() == "pointer: pointer", "native source")
	_, e = page.Actions.Agent.Act(behavior.AgentRequest{Ref: stale[0].Ref, Action: "toggle"})
	check(errors.Is(e, behavior.ErrAgentStale) && page.Actions.Notify.Peek(), "old ref rejected")
	click(page.Actions.Invoke.Root)
	check(!page.Actions.Notify.Peek() && page.Actions.Origin.Peek() == "agent: toggle", "same action agent source")
	click(page.Actions.Permit.Root)
	click(page.Actions.Invoke.Root)
	check(!page.Actions.Notify.Peek() && page.Actions.Status.Peek() == "Denied · no change", "policy denial no state change")
	frame(filepath.Join(*out, "behavior-lab-tested.png"))
	fmt.Println("native behavior integration passed: 2 search pickers, virtual window, reorder, same-action agent, stale rejection and policy denial")
}
