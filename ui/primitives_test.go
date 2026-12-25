package ui

import (
	"math"
	"testing"
)

func TestStyleLayers(t *testing.T) {
	st, e := ResolveClasses(ControlState{Checked: true, FocusVisible: true}, "size-5 rounded-md checked:bg-zinc-950 border", "p-3 rounded-lg", "checked:bg-blue-600", "size-6 px-2 rounded-full checked:focus-visible:border-2")
	if e != nil || st.W != 24 || st.H != 24 || st.PX != 8 || st.PY != 12 || st.Radius != 1000 || st.BG != 0x2563eb || st.BorderWidth != 2 {
		t.Fatalf("%+v %v", st, e)
	}
	st, e = ResolveClasses(ControlState{Checked: true}, "checked:bg-zinc-950", "bg-white")
	if e != nil || st.BG != 0xffffff {
		t.Fatal("instance base did not override prior active variant")
	}
	if _, e = ResolveClasses(ControlState{}, "bogus:bg-white"); e == nil {
		t.Fatal("accepted invalid variant")
	}
}
func TestCheckboxControlled(t *testing.T) {
	s := NewRuntime().Scope()
	defer s.Dispose()
	value := s.State(false)
	disabled := s.State(false)
	c := Checkbox(s, "Notifications", value, ControlOptions{Disabled: disabled})
	r := Box("bg-white", c.Root)
	r.Layout(Rect{X: 0, Y: 0, W: 500, H: 100})
	f := NewFocusScope(r, c)
	label := c.Root.Children[1].Bounds
	if !f.Handle(ControlInput{Kind: 2, X: label.X + 2, Y: label.Y + 2}) || !value.Peek() {
		t.Fatal("label not activation")
	}
	f.Handle(ControlInput{Kind: 5, Key: 32})
	if value.Peek() {
		t.Fatal("space did not toggle")
	}
	f.Handle(ControlInput{Kind: 5, Key: 32, Repeat: true})
	if value.Peek() {
		t.Fatal("repeat toggled")
	}
	value.Set(true)
	if !c.Semantics().Checked || len(c.Root.Children[0].Children) != 1 {
		t.Fatal("external state not reflected")
	}
	disabled.Set(true)
	f.Handle(ControlInput{Kind: 2, X: label.X + 2, Y: label.Y + 2})
	f.Handle(ControlInput{Kind: 5, Key: 32})
	if !value.Peek() {
		t.Fatal("disabled toggled")
	}
}
func TestFocusOverlayAndReorder(t *testing.T) {
	s := NewRuntime().Scope()
	defer s.Dispose()
	a, b := s.State(false), s.State(false)
	c1, c2 := Checkbox(s, "A", a, ControlOptions{}), Checkbox(s, "B", b, ControlOptions{})
	root := Box("", c1.Root, c2.Root)
	root.Layout(Rect{X: 0, Y: 0, W: 500, H: 200})
	f := NewFocusScope(root, c1, c2)
	f.Tab(false)
	if f.Focused != c1 {
		t.Fatal("first focus")
	}
	root.Children = []*Node{c2.Root, c1.Root}
	root.Layout(Rect{X: 0, Y: 0, W: 500, H: 200})
	f.Handle(ControlInput{Kind: 5, Key: 32})
	if !a.Peek() || b.Peek() {
		t.Fatal("reordered focus changed identity")
	}
	f.Tab(true)
	if f.Focused != c2 {
		t.Fatal("reverse tab wrong")
	}
	btn := ActionButton(s, "Modal", nil, ControlOptions{})
	f.ShowOverlay(Box("", btn.Root), btn)
	f.Tab(false)
	if f.Focused != btn {
		t.Fatal("modal focus escaped")
	}
	f.Handle(ControlInput{Kind: 5, Key: 27})
	if f.Focused != c2 {
		t.Fatal("focus not restored")
	}
}
func TestTextInput(t *testing.T) {
	s := NewRuntime().Scope()
	defer s.Dispose()
	v := s.State("Olá")
	c := TextInput(s, "Name", v, ControlOptions{})
	f := NewFocusScope(Box("", c.Root), c)
	f.Tab(false)
	f.Handle(ControlInput{Kind: 4, Text: " ✓"})
	if v.Peek() != "Olá ✓" {
		t.Fatal(v.Peek())
	}
	f.Handle(ControlInput{Kind: 5, Key: 8})
	if v.Peek() != "Olá " {
		t.Fatal(v.Peek())
	}
	v.Set("New")
	if c.Root.Label != "New" {
		t.Fatal("external update")
	}
}
func TestMixedAndUnstyled(t *testing.T) {
	s := NewRuntime().Scope()
	defer s.Dispose()
	v, m := s.State(false), s.State(true)
	c := Checkbox(s, "All", v, ControlOptions{Indeterminate: m, Styles: Styles{Unstyled: true, Instance: Classes{"control": "size-6 border border-blue-600", "label": "text-zinc-950"}}})
	if c.Root.Children[0].Style.BG != 0 || !c.Semantics().Indeterminate {
		t.Fatal("unstyled/mixed")
	}
	c.Activate()
	if m.Peek() || !v.Peek() {
		t.Fatal("mixed activation")
	}
}

func TestSliderThumbAndSelectLayout(t *testing.T) {
	s := NewRuntime().Scope()
	defer s.Dispose()
	value := s.State(0)
	slider := Slider(s, "Volume", value, ControlOptions{})
	root := Box("bg-white", slider.Root)
	root.Layout(Rect{X: 0, Y: 0, W: 480, H: 120})
	track := slider.Root.Children[0]
	knob := track.Children[1].Children[0]
	if knob.Bounds.X != track.Bounds.X {
		t.Fatalf("zero thumb %v track %v", knob.Bounds, track.Bounds)
	}
	value.Set(100)
	root.Layout(Rect{X: 0, Y: 0, W: 480, H: 120})
	if math.Abs(knob.Bounds.X+knob.Bounds.W-track.Bounds.X-track.Bounds.W) > .001 {
		t.Fatalf("end thumb %v track %v", knob.Bounds, track.Bounds)
	}
	value.Set(50)
	root.Layout(Rect{X: 0, Y: 0, W: 480, H: 120})
	if math.Abs(knob.Bounds.X+knob.Bounds.W/2-track.Bounds.X-track.Bounds.W/2) > .001 {
		t.Fatal("half thumb not centered")
	}
	selected := s.State("System")
	selectBox := Select(s, "Theme", selected, []string{"System", "Light"}, func() *FocusScope { return nil }, ControlOptions{})
	selectBox.Root.Layout(Rect{X: 0, Y: 0, W: 300, H: 36})
	label, icon := selectBox.Root.Children[0], selectBox.Root.Children[1]
	if label.Bounds.X != 12 || math.Abs(icon.Bounds.X+icon.Bounds.W-288) > .001 {
		t.Fatalf("wrong inline alignment %v %v", label.Bounds, icon.Bounds)
	}
	selected.Set("Light")
	if label.Label != "Light" {
		t.Fatal("select did not update label")
	}
}

func TestRovingGroupOneTabStop(t *testing.T) {
	s := NewRuntime().Scope()
	defer s.Dispose()
	v := s.State("b")
	a, b, c := Radio(s, "A", v, "a", ControlOptions{}), Radio(s, "B", v, "b", ControlOptions{}), Radio(s, "C", v, "c", ControlOptions{})
	button := ActionButton(s, "Next", nil, ControlOptions{})
	root := Box("", a.Root, b.Root, c.Root, button.Root)
	root.Layout(Rect{X: 0, Y: 0, W: 500, H: 300})
	f := NewFocusScope(root, a, b, c, button)
	f.Tab(false)
	if f.Focused != b {
		t.Fatal("group selected tab stop")
	}
	f.Handle(ControlInput{Kind: 5, Key: 1073741903})
	if f.Focused != c || v.Peek() != "c" {
		t.Fatal("arrow selection")
	}
	f.Tab(false)
	if f.Focused != button {
		t.Fatal("group should have one tab stop")
	}
	f.Tab(true)
	if f.Focused != c {
		t.Fatal("back tab selected")
	}
}

func TestNativePointerDragAndCancel(t *testing.T) {
	s := NewRuntime().Scope()
	defer s.Dispose()
	clicked := s.State(false)
	c := Checkbox(s, "Click target", clicked, ControlOptions{})
	body := Box("h-[400px]", c.Root)
	view := ScrollView("h-[100px] w-[200px]", body)
	root := Box("", view)
	root.Layout(Rect{X: 0, Y: 0, W: 200, H: 100})
	f := NewFocusScope(root, c)
	f.Tab(false)
	if f.Focused != c {
		t.Fatal("missing focus")
	}
	track := view.Children[1].Bounds
	if track.W <= 0 || track.H <= 0 {
		t.Fatalf("missing scrollbar %+v", track)
	}
	x, y := track.X+track.W/2, track.Y+track.H/2
	input := func(kind int, id uint64, primary bool, x, y float64) bool {
		return f.Handle(ControlInput{Kind: kind, PointerID: id, PointerType: PointerTouch, Primary: primary, X: x, Y: y})
	}
	if !input(7, 10, true, x, y) || f.scrollDrag == nil {
		t.Fatal("drag not captured")
	}
	if input(6, 20, false, x, y+500) || view.ScrollY != 0 {
		t.Fatal("secondary moved primary drag")
	}
	if !input(2, 10, true, x, 500) || f.scrollDrag != nil || view.ScrollY <= 0 {
		t.Fatal("outside release did not end scroll drag")
	}
	root.Layout(Rect{X: 0, Y: 0, W: 200, H: 100})
	track = view.Children[1].Bounds
	if !input(7, 11, true, track.X+track.W/2, track.Y+track.H/2) || f.scrollDrag == nil {
		t.Fatal("second drag not captured")
	}
	if !input(11, 11, true, 0, 0) || f.scrollDrag != nil || f.Focused != c {
		t.Fatal("cancel failed or dropped focus")
	}
	before := view.ScrollY
	input(6, 11, false, x, -100)
	input(2, 20, false, c.Root.Bounds.X+1, c.Root.Bounds.Y+1)
	if view.ScrollY != before || clicked.Peek() {
		t.Fatal("secondary release or motion modified cancelled interaction")
	}
}
