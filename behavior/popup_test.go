package behavior

import "testing"

func TestPopupLifecycle(t *testing.T) {
	p := NewPopup[string](ConfigForPopup(DialogPreset))
	if p.Mounted() || p.IsOpen() {
		t.Fatal("initial state")
	}
	g := p.Open("payload", "trigger", "focused")
	if !p.Mounted() || !p.IsOpen() || p.Payload != "payload" || !p.FinishOpen(g) {
		t.Fatal("open")
	}
	parts := p.Parts("a")
	if !parts.Content.Modal || parts.Trigger.Controls != parts.Content.ID || parts.Content.LabelledBy != parts.Title.ID || parts.Backdrop.Hidden {
		t.Fatal(parts)
	}
	closeG, ok := p.Close(CloseEscape)
	if !ok || !p.Mounted() || p.IsOpen() || !p.Parts("a").Content.Inert {
		t.Fatal("exit mount")
	}
	next := p.Open("new", "trigger", "other")
	if _, ok = p.FinishClose(closeG); ok || !p.FinishOpen(next) {
		t.Fatal("old animation corrupted reopening")
	}
	closeG, ok = p.Close(CloseOutside)
	if !ok {
		t.Fatal("outside")
	}
	restore, done := p.FinishClose(closeG)
	if !done || restore != "other" || p.Mounted() || p.Payload != "" {
		t.Fatal(restore, done)
	}
	tt := NewPopup[string](ConfigForPopup(TooltipPreset))
	tt.Open("tip", "", "")
	if _, ok := tt.Close(CloseOutside); ok {
		t.Fatal("tooltip outside preset")
	}
	if _, ok := tt.Close(CloseEscape); !ok {
		t.Fatal("escape")
	}
}
func TestPositionPopupFlipsAndClamps(t *testing.T) {
	v := Rect{0, 0, 300, 200}
	anchor := Rect{260, 170, 25, 15}
	p := PositionPopup(anchor, Point{100, 70}, v, PositionOptions{Side: SideBottom, Align: AlignStart, Gap: 6, Padding: 8, ArrowPadding: 8})
	if p.Side != SideTop || !p.Flipped || p.Clipped || p.Rect.X != 192 || p.Rect.Y != 94 || p.Arrow.Y != 70 || p.Arrow.X > 92 {
		t.Fatalf("%+v", p)
	}
	huge := PositionPopup(anchor, Point{1000, 1000}, v, PositionOptions{Padding: 10})
	if !huge.Clipped || huge.Rect != (Rect{10, 10, 280, 180}) {
		t.Fatal(huge)
	}
	rtl := PositionPopup(Rect{50, 10, 70, 10}, Point{40, 20}, v, PositionOptions{Align: AlignStart, RTL: true})
	if rtl.Rect.X != 80 {
		t.Fatal(rtl)
	}
	noFlip := PositionPopup(anchor, Point{100, 70}, v, PositionOptions{Side: SideBottom, DisableFlip: true})
	if noFlip.Side != SideBottom || !noFlip.Clipped {
		t.Fatal(noFlip)
	}
}
func TestLayerStack(t *testing.T) {
	var s LayerStack
	var event PopupCloseReason
	if e := s.Push(Layer{ID: "modal", Config: ConfigForPopup(DialogPreset), Targets: []string{"save"}, OnDismiss: func(r PopupCloseReason) { event = r; s.Remove("modal") }}); e != nil {
		t.Fatal(e)
	}
	if s.AllowsTarget("background") || !s.AllowsTarget("save") {
		t.Fatal("modal scope")
	}
	off1 := s.Persist("toast")
	off2 := s.Persist("toast")
	off1()
	off1()
	if !s.AllowsTarget("toast") {
		t.Fatal("persistent refcount")
	}
	off2()
	if s.AllowsTarget("toast") {
		t.Fatal("persist leak")
	}
	if e := s.Push(Layer{ID: "menu", Config: ConfigForPopup(PopoverPreset), Targets: []string{"choose"}, OnDismiss: func(r PopupCloseReason) { event = r; s.Remove("menu") }}); e != nil {
		t.Fatal(e)
	}
	if !s.AllowsTarget("choose") || s.AllowsTarget("page") {
		t.Fatal("nested")
	}
	if e := s.Push(Layer{ID: "menu"}); e == nil {
		t.Fatal("duplicate")
	}
	if id, c := s.OutsidePress("save"); id != "menu" || !c || event != CloseOutside {
		t.Fatal(id, c, event)
	}
	if id, ok := s.Escape(); id != "modal" || !ok || event != CloseEscape {
		t.Fatal(id, ok, event)
	}
	if !s.AllowsTarget("page") {
		t.Fatal("removed modal still blocks")
	}
}
func TestPopupController(t *testing.T) {
	var c PopupController[string]
	id, ch, ok := c.Begin()
	if !ok {
		t.Fatal("begin")
	}
	if _, _, ok := c.Begin(); ok {
		t.Fatal("concurrent begin")
	}
	if c.Resolve(id+1, PopupResult[string]{Value: "bad", Accepted: true}) {
		t.Fatal("stale")
	}
	if !c.Resolve(id, PopupResult[string]{Value: "good", Accepted: true}) {
		t.Fatal("resolve")
	}
	r := <-ch
	if r.Value != "good" || !r.Accepted {
		t.Fatal(r)
	}
	if _, more := <-ch; more {
		t.Fatal("result must close")
	}
	next, ch2, ok := c.Begin()
	if !ok || next == id || c.Cancel(id, CloseEscape) || !c.Cancel(next, CloseEscape) {
		t.Fatal("reuse")
	}
	if r := <-ch2; r.Accepted || r.Reason != CloseEscape {
		t.Fatal(r)
	}
}
