package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/demo/pages"
	engine "github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/ui"
	"log"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	out := flag.String("capture", "", "capture demo and exercise native events")
	flag.Parse()
	if *out == "" {
		must(app.Run(context.Background(), pages.NewKitchen()))
		return
	}
	page, story, err := pages.KitchenStory()
	must(err)
	defer story.Close()
	f := page.Focus
	w, e := ui.OpenBackend("Voa — Component kitchen sink", 1320, 924, true)
	must(e)
	defer w.Close()
	atlas, e := ui.NewAtlasRenderer(w)
	must(e)
	defer atlas.Close()
	frame := func(path string) {
		tree, poses := f.LayerTree()
		if len(poses) == 0 {
			_, e := engine.AwaitFixtureFrame(w, func() (ui.AtlasStats, error) { return atlas.Frame(tree, true, path) })
			must(e)
		} else {
			_, e := atlas.PrepareMotionScene(tree)
			must(e)
			_, e = engine.AwaitFixtureFrame(w, func() (ui.AtlasStats, error) { return atlas.MotionFrame(poses, path) })
			must(e)
		}
	}
	frame("")
	must(os.MkdirAll(*out, 0755))
	frame(filepath.Join(*out, "kitchen-sink.png"))
	native := func(e ui.ControlInput) { v, e2 := w.InjectControl(e); must(e2); must(story.Control(v)); frame("") }
	clickNode := func(n *ui.Node) { b := n.Bounds; native(ui.ControlInput{Kind: 2, X: b.X + b.W/2, Y: b.Y + b.H/2}) }
	key := func(k int) { native(ui.ControlInput{Kind: 5, Key: k}) }
	clickNode(page.Toggles.Alerts.Root.Children[1])
	check(!page.Settings.EmailAlerts.Peek(), "checkbox label")
	key(32)
	check(page.Settings.EmailAlerts.Peek(), "keyboard activation")
	native(ui.ControlInput{Kind: 5, Key: 32, Repeat: true})
	check(page.Settings.EmailAlerts.Peek(), "repeat ignored")
	must(story.Send(pages.EnableMarketing()))
	frame("")
	check(page.Toggles.Marketing.Semantics().Checked, "external signal")
	clickNode(page.Toggles.Mixed.Root)
	check(page.Toggles.All.Peek() && !page.Toggles.Indeterminate.Peek(), "mixed resolves checked")
	clickNode(page.Toggles.Disabled.Root)
	check(!page.Toggles.Disabled.Semantics().Checked, "disabled control")
	clickNode(page.Form.Name.Root)
	native(ui.ControlInput{Kind: 4, Text: " G"})
	check(page.Settings.Name.Peek() == "Alex G", "native text")
	key(8)
	check(page.Settings.Name.Peek() == "Alex ", "backspace")
	clickNode(page.Toggles.AutoSave.Root)
	check(!page.Settings.AutoSave.Peek(), "switch")
	clickNode(page.Selection.Dark.Root)
	check(page.Settings.Mode.Peek() == "Dark" && !page.Selection.System.Semantics().Checked, "radio exclusivity")
	key(1073741903)
	check(page.Settings.Mode.Peek() == "System" && f.Focused == page.Selection.System, "radio arrow")
	key(1073741904)
	check(page.Settings.Mode.Peek() == "Dark" && f.Focused == page.Selection.Dark, "radio arrow back")
	clickNode(page.Selection.Volume.Root.Children[0])
	key(1073741903)
	check(page.Settings.Volume.Peek() == 55, "slider pointer and arrow")
	rail := page.Selection.Volume.Root.Children[0].Bounds
	native(ui.ControlInput{Kind: 7, X: rail.X + rail.W/2, Y: rail.Y + rail.H/2})
	native(ui.ControlInput{Kind: 6, X: rail.X + rail.W - 8, Y: rail.Y + rail.H/2})
	check(page.Settings.Volume.Peek() >= 99, "shared drag moves thumb")
	key(27)
	check(page.Settings.Volume.Peek() == 55, "Escape restores drag value")
	native(ui.ControlInput{Kind: 7, X: rail.X + rail.W/2, Y: rail.Y + rail.H/2})
	native(ui.ControlInput{Kind: 6, X: rail.X + rail.W*.75, Y: rail.Y + rail.H/2})
	native(ui.ControlInput{Kind: 2, X: rail.X + rail.W*.75, Y: rail.Y + rail.H/2})
	check(page.Settings.Volume.Peek() > 70 && page.Settings.Volume.Peek() < 80, "drag commit")
	clickNode(page.Tabs.Details.Root)
	check(page.Tabs.Selected.Peek() == "Details", "tab")
	clickNode(page.Shortcuts.Trigger.Root)
	check(!page.Shortcuts.Open.Peek(), "disclosure")
	clickNode(page.Selection.Theme.Root)
	check(f.OverlayOpen(), "select overlay")
	frame(filepath.Join(*out, "anchored-select.png"))
	native(ui.ControlInput{Kind: 4, Text: "l"})
	check(f.Focused == page.Selection.Theme.Popup.Controls[0] && page.Selection.Value.Peek() == "System", "select typeahead highlights only")
	key(13)
	check(page.Selection.Value.Peek() == "Light" && !f.OverlayOpen(), "select choice")
	clickNode(page.Dialog.Open.Root)
	check(f.OverlayOpen(), "open modal")
	frame(filepath.Join(*out, "kitchen-dialog.png"))
	clickNode(page.Form.Save.Root)
	check(f.OverlayOpen() && page.Status.Peek() != "Saved preferences for Alex ", "background blocked")
	key(9)
	check(f.Focused == page.Dialog.Confirm, "modal trap")
	key(9)
	check(f.Focused == page.Dialog.Cancel, "modal loop")
	native(ui.ControlInput{Kind: 5, Key: 9, Shift: true})
	check(f.Focused == page.Dialog.Confirm, "reverse modal focus")
	check(page.Dialog.Confirm.Root.Style.RingWidth == 2, "focus ring retained")
	key(27)
	check(!f.OverlayOpen() && f.Focused == page.Dialog.Open, "escape restores trigger")
	clickNode(page.Form.Save.Root)
	check(page.Status.Peek() == "Saved preferences for Alex ", "button action")
	frame(filepath.Join(*out, "kitchen-interacted.png"))
	for i, link := range page.Menu {
		label := link.Semantics().Name
		clickNode(link.Root)
		check(story.Model().Page == label && link.Semantics().Checked, "navigate to "+label)
		slug := strings.NewReplacer(" ", "-", "&", "and").Replace(strings.ToLower(label))
		frame(filepath.Join(*out, fmt.Sprintf("%02d-%s.png", i+1, slug)))
	}
	clickNode(page.Collapse.Root)
	check(story.Model().Collapsed, "collapse sidebar")
	frame(filepath.Join(*out, "collapsed.png"))
	clickNode(page.Menu[0].Root)
	check(story.Model().Page == "Gallery" && page.Settings.Name.Peek() == "Alex ", "return with edits")
	clickNode(page.Collapse.Root)
	check(!story.Model().Collapsed, "expand sidebar")
	must(atlas.ValidateAtlas())
	renderer, device := w.Backend()
	fmt.Printf("native checks passed / %s / %s\n", renderer, device)
}
func must(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
func check(ok bool, msg string) {
	if !ok {
		log.Fatal("assertion failed: " + msg)
	}
}
