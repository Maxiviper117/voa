package main

import (
	"flag"
	"fmt"
	"github.com/Maxiviper117/voa/ui"
	"log"
	"os"
	"path/filepath"
)

func main() {
	out := flag.String("capture", "", "capture demo and exercise native events")
	flag.Parse()
	rt := ui.NewRuntime()
	s := rt.Scope()
	defer s.Dispose()
	controls := []*ui.Control{}
	add := func(c *ui.Control) *ui.Node { controls = append(controls, c); return c.Root }
	title := func(t string) *ui.Node { return ui.Text(t, "text-lg font-semibold text-zinc-950") }
	note := func(t string) *ui.Node { return ui.Text(t, "text-sm text-zinc-500") }
	small := func(t string) *ui.Node { return ui.Text(t, "text-xs font-semibold text-zinc-600") }
	card := func(t, d string, children ...*ui.Node) *ui.Node {
		return ui.Box("flex-1 bg-white rounded-xl border border-zinc-200 p-5 gap-2.5", append([]*ui.Node{title(t), note(d)}, children...)...)
	}
	row := func(nodes ...*ui.Node) *ui.Node { return ui.Box("flex-row items-center gap-3", nodes...) }
	outline := ui.ControlOptions{Styles: ui.Styles{Instance: ui.Classes{"root": "bg-white text-zinc-950 border-zinc-300 hover:bg-zinc-100"}}}
	disabled := s.State(true)
	logstate := s.State("Ready • interact with any component")
	record := func(msg string) { logstate.Set(msg) }
	a, b, c := s.State(true), s.State(false), s.State(true)
	name := s.State("Alex")
	email := s.State("alex@example.com")
	enabled := s.State(true)
	radio := s.State("System")
	volume := s.State(65)
	checkbox := ui.Checkbox(s, "Email notifications", a, ui.ControlOptions{})
	off := ui.Checkbox(s, "Marketing updates", b, ui.ControlOptions{})
	special := ui.Checkbox(s, "Custom round control", c, ui.ControlOptions{Styles: ui.Styles{Theme: ui.Classes{"control": "size-5 rounded-md"}, Variant: ui.Classes{"control": "checked:bg-blue-600 checked:border-blue-600"}, Instance: ui.Classes{"control": "size-6 rounded-full border-2", "indicator": "size-4"}}})
	mixedOn, mixed := s.State(false), s.State(true)
	mixedCheck := ui.Checkbox(s, "Select all (mixed)", mixedOn, ui.ControlOptions{Indeterminate: mixed})
	lock := ui.Checkbox(s, "Disabled option", s.State(false), ui.ControlOptions{Disabled: disabled})
	nameInput := ui.TextInput(s, "Name", name, ui.ControlOptions{})
	emailInput := ui.TextInput(s, "Email", email, ui.ControlOptions{})
	slider := ui.Slider(s, "Volume", volume, ui.ControlOptions{})
	sw := ui.Switch(s, "Auto-save preferences", enabled, ui.ControlOptions{})
	primary := ui.ActionButton(s, "Save changes", func() { record("Saved preferences for " + name.Peek()) }, ui.ControlOptions{})
	secondary := ui.ActionButton(s, "Reset", func() {
		rt.Batch(func() {
			a.Set(true)
			b.Set(false)
			c.Set(true)
			enabled.Set(true)
			name.Set("Alex")
			email.Set("alex@example.com")
			radio.Set("System")
			volume.Set(65)
		})
		record("Preferences reset")
	}, outline)
	var f *ui.FocusScope
	selectValue := s.State("System")
	selectControl := ui.Select(s, "Theme", selectValue, []string{"Light", "Dark", "System"}, func() *ui.FocusScope { return f }, ui.ControlOptions{})
	selectBtn := selectControl.Control
	choices := selectControl.Popup.Controls
	confirm := ui.ActionButton(s, "Confirm", func() { record("Confirmed dialog action"); f.CloseOverlay() }, ui.ControlOptions{})
	cancel := ui.ActionButton(s, "Cancel", func() { f.CloseOverlay() }, outline)
	dialog := ui.Dialog("Save your preferences?", "Your settings will be applied to this workspace.", cancel, confirm)
	openDialog := ui.ActionButton(s, "Open dialog", func() { dialog.Open(f, nil) }, outline)
	opened := s.State(true)
	disclosure, disclosureRoot := ui.Disclosure(s, "Keyboard shortcuts", opened, ui.Box("bg-zinc-50 border border-zinc-200 p-3 rounded-md gap-1", small("SPACE / ENTER"), note("Activate focused controls"), small("TAB / SHIFT + TAB"), note("Navigate controls")), outline)
	controls = append(controls, disclosure)
	selected := s.State("Overview")
	tabStyle := ui.ControlOptions{Styles: ui.Styles{Instance: ui.Classes{"root": "bg-zinc-100 text-zinc-600 border-zinc-100 checked:bg-white checked:text-zinc-950 checked:border-zinc-200 hover:bg-zinc-200 h-8"}}}
	tab1 := ui.ChoiceButton(s, "Overview", "Overview", selected, tabStyle)
	tab2 := ui.ChoiceButton(s, "Details", "Details", selected, tabStyle)
	tabContent := s.LiveText(s.Format(selected, func(v string) string {
		if v == "Overview" {
			return "A native, reactive UI."
		}
		return "Rendered with SDL and a glyph atlas."
	}), "text-sm text-zinc-600")
	status := s.LiveText(logstate, "text-sm text-zinc-700")
	r1 := ui.Radio(s, "Light", radio, "Light", ui.ControlOptions{})
	r2 := ui.Radio(s, "Dark", radio, "Dark", ui.ControlOptions{})
	r3 := ui.Radio(s, "System", radio, "System", ui.ControlOptions{})
	root := ui.Box("bg-zinc-50 p-7 gap-4",
		ui.Box("flex-row justify-between items-center h-12", row(ui.Box("size-10 bg-zinc-950 rounded-lg items-center justify-center", ui.Icon("lucide/zap", "size-6 text-white")), ui.Box("gap-1", ui.Text("Voa", "text-2xl font-semibold text-zinc-950"), ui.Text("NATIVE GO UI / PRIMITIVES", "text-xs font-mono text-zinc-500"))), ui.Box("bg-white border border-zinc-200 rounded-full px-3 py-2", small("REACTIVE  •  UTILITY-FIRST  •  NO WEBVIEW"))),
		ui.Box("gap-1", ui.Text("Component kitchen sink", "text-3xl font-semibold text-zinc-950"), note("Live controls, shared behavior, and fully customizable styling slots.")),
		ui.Box("flex-row gap-4 ",
			card("Buttons & inputs", "Forms with signal-controlled values.", small("BUTTONS"), row(add(primary), add(secondary)), add(ui.ActionButton(s, "Disabled action", nil, ui.ControlOptions{Disabled: disabled})), small("NAME"), add(nameInput), small("EMAIL"), add(emailInput)),
			card("Checkboxes & switches", "Same behavior, different appearance.", small("CHECKBOX"), add(checkbox), add(off), add(special), add(mixedCheck), add(lock), small("SWITCH"), add(sw)),
			card("Selection & slider", "Radio choices and keyboard controls.", small("COLOR MODE"), row(add(r1), add(r2), add(r3)), small("SELECT"), add(selectBtn), small("VOLUME"), add(slider), ui.Box("bg-zinc-50 rounded-md p-3 gap-1", small("CURRENT VALUE"), s.LiveText(s.Format(radio, func(v string) string { return "Mode: " + v }), "text-sm text-zinc-700")))),
		ui.Box("flex-row gap-4 ",
			card("Tabs", "Controlled by one signal.", ui.Box("flex-row bg-zinc-100 rounded-lg p-1 gap-1", add(tab1), add(tab2)), ui.Box("bg-zinc-50 border border-zinc-200 rounded-md p-4 gap-2", s.LiveText(selected, "text-base text-zinc-950 font-semibold"), tabContent)),
			card("Disclosure", "Content enters and leaves the focus tree.", disclosureRoot),
			card("Overlay", "Modal focus containment and restoration.", add(openDialog), note("Open a real modal, navigate with Tab."), note("Escape dismisses it."), ui.Box("bg-zinc-50 rounded-md border border-zinc-200 p-3 gap-1", small("STYLE SYSTEM"), note("Defaults → theme → variant → instance")))),
		ui.Box("h-12 flex-row justify-between items-center border border-zinc-200 rounded-lg bg-white px-4", row(ui.Box("size-2 bg-blue-600 rounded-full"), status), small("CLICK / TAB / SPACE / ESC")))
	f = ui.NewFocusScope(root, controls...)
	w, e := ui.OpenBackend("Voa — Component kitchen sink", 1320, 924, true)
	must(e)
	defer w.Close()
	atlas, e := ui.NewAtlasRenderer(w)
	must(e)
	defer atlas.Close()
	frame := func(path string) {
		tree, poses := f.LayerTree()
		if len(poses) == 0 {
			_, e := atlas.Frame(tree, true, path)
			must(e)
		} else {
			_, e := atlas.PrepareMotionScene(tree)
			must(e)
			_, e = atlas.MotionFrame(poses, path)
			must(e)
		}
	}
	frame("")
	if *out == "" {
		for {
			e := w.PollControl(100)
			if e.Kind == 1 {
				return
			}
			if f.Handle(e) {
				frame("")
			}
		}
	}
	must(os.MkdirAll(*out, 0755))
	frame(filepath.Join(*out, "kitchen-sink.png"))
	native := func(e ui.ControlInput) { v, e2 := w.InjectControl(e); must(e2); f.Handle(v); frame("") }
	clickNode := func(n *ui.Node) { b := n.Bounds; native(ui.ControlInput{Kind: 2, X: b.X + b.W/2, Y: b.Y + b.H/2}) }
	key := func(k int) { native(ui.ControlInput{Kind: 5, Key: k}) }
	clickNode(checkbox.Root.Children[1])
	check(!a.Peek(), "checkbox label")
	key(32)
	check(a.Peek(), "keyboard activation")
	native(ui.ControlInput{Kind: 5, Key: 32, Repeat: true})
	check(a.Peek(), "repeat ignored")
	b.Set(true)
	frame("")
	check(off.Semantics().Checked, "external signal")
	clickNode(mixedCheck.Root)
	check(mixedOn.Peek() && !mixed.Peek(), "mixed resolves checked")
	clickNode(lock.Root)
	check(!lock.Semantics().Checked, "disabled control")
	clickNode(nameInput.Root)
	native(ui.ControlInput{Kind: 4, Text: " G"})
	check(name.Peek() == "Alex G", "native text")
	key(8)
	check(name.Peek() == "Alex ", "backspace")
	clickNode(sw.Root)
	check(!enabled.Peek(), "switch")
	clickNode(r2.Root)
	check(radio.Peek() == "Dark" && !r3.Semantics().Checked, "radio exclusivity")
	key(1073741903)
	check(radio.Peek() == "System" && f.Focused == r3, "radio arrow")
	key(1073741904)
	check(radio.Peek() == "Dark" && f.Focused == r2, "radio arrow back")
	clickNode(slider.Root.Children[0])
	key(1073741903)
	check(volume.Peek() == 55, "slider pointer and arrow")
	rail := slider.Root.Children[0].Bounds
	native(ui.ControlInput{Kind: 7, X: rail.X + rail.W/2, Y: rail.Y + rail.H/2})
	native(ui.ControlInput{Kind: 6, X: rail.X + rail.W - 8, Y: rail.Y + rail.H/2})
	check(volume.Peek() >= 99, "shared drag moves thumb")
	key(27)
	check(volume.Peek() == 55, "Escape restores drag value")
	native(ui.ControlInput{Kind: 7, X: rail.X + rail.W/2, Y: rail.Y + rail.H/2})
	native(ui.ControlInput{Kind: 6, X: rail.X + rail.W*.75, Y: rail.Y + rail.H/2})
	native(ui.ControlInput{Kind: 2, X: rail.X + rail.W*.75, Y: rail.Y + rail.H/2})
	check(volume.Peek() > 70 && volume.Peek() < 80, "drag commit")
	clickNode(tab2.Root)
	check(selected.Peek() == "Details", "tab")
	clickNode(disclosure.Root)
	check(!opened.Peek(), "disclosure")
	clickNode(selectBtn.Root)
	check(f.OverlayOpen(), "select overlay")
	frame(filepath.Join(*out, "anchored-select.png"))
	native(ui.ControlInput{Kind: 4, Text: "l"})
	check(f.Focused == choices[0] && selectValue.Peek() == "System", "select typeahead highlights only")
	key(13)
	check(selectValue.Peek() == "Light" && !f.OverlayOpen(), "select choice")
	clickNode(openDialog.Root)
	check(f.OverlayOpen(), "open modal")
	frame(filepath.Join(*out, "kitchen-dialog.png"))
	clickNode(primary.Root)
	check(f.OverlayOpen() && logstate.Peek() != "Saved preferences for Alex ", "background blocked")
	key(9)
	check(f.Focused == confirm, "modal trap")
	key(9)
	check(f.Focused == cancel, "modal loop")
	native(ui.ControlInput{Kind: 5, Key: 9, Shift: true})
	check(f.Focused == confirm, "reverse modal focus")
	check(confirm.Root.Style.RingWidth == 2, "focus ring retained")
	key(27)
	check(!f.OverlayOpen() && f.Focused == openDialog, "escape restores trigger")
	clickNode(primary.Root)
	check(logstate.Peek() == "Saved preferences for Alex ", "button action")
	frame(filepath.Join(*out, "kitchen-interacted.png"))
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
