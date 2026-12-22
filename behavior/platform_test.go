package behavior

import "testing"

func TestPlatformShortcut(t *testing.T) {
	if !MatchChord("mod+shift+k", "shift+cmd+K", OSMac) || MatchChord("mod+k", "cmd+K", OSWindows) || MatchChord("ctrl+k", "ctrl+shift+k", OSLinux) {
		t.Fatal("shortcut")
	}
	if MatchChord("ctrl+ctrl+k", "ctrl+k", OSLinux) {
		t.Fatal("invalid")
	}
	if s, e := DisplayShortcut("mod+shift+k", OSMac); e != nil || s != "⇧⌘K" {
		t.Fatal(s, e)
	}
	if s, e := AccessibleShortcut("mod+left", OSLinux); e != nil || s != "Control+ArrowLeft" {
		t.Fatal(s, e)
	}
}
func TestPlatformLocalePointerAnnouncements(t *testing.T) {
	if !IsRTL("ar") || !IsRTL("az-Arab") || IsRTL("ar-Latn") || IsRTL("pt-PT") {
		t.Fatal("locale")
	}
	p := NewPointerPreference(PointerInfo{PointerMouse, true})
	if p.Update(PointerInfo{PointerMouse, true}) || !p.Update(PointerInfo{PointerTouch, false}) || p.Current().CanHover {
		t.Fatal("pointer")
	}
	var msg Announcement
	a := PrepareAnnouncements(func(v Announcement) { msg = v })
	if !a.Announce("Moved", Assertive) || msg.Message != "Moved" || msg.Priority != Assertive || a.Announce(" ", Polite) {
		t.Fatal(msg)
	}
	if PrepareAnnouncements(nil).Announce("Not spoken", Polite) {
		t.Fatal("no sink")
	}
}
func TestViewportBehavior(t *testing.T) {
	s := ViewportState{Visible: Rect{0, 0, 400, 800}, Scale: 1}
	v := NewViewportTracker(s)
	calls := 0
	cancel := v.Subscribe(func(ViewportState) { calls++ })
	s.Keyboard = Rect{0, 500, 400, 300}
	s.HasKeyboard = true
	if !v.Update(s) || v.Update(s) || calls != 1 {
		t.Fatal("viewport")
	}
	if y := AvoidKeyboard(Rect{5, 480, 100, 30}, s, 5); y != -15 {
		t.Fatal(y)
	}
	if y := AvoidKeyboard(Rect{5, 300, 100, 30}, s, 5); y != 0 {
		t.Fatal(y)
	}
	if !MatchesSheet(s.Visible, 600, 400) || MatchesSheet(Rect{0, 0, 1000, 800}, 600, 400) {
		t.Fatal("sheet")
	}
	cancel()
	s.Scale = 2
	v.Update(s)
	if calls != 1 {
		t.Fatal("unsubscribe")
	}
}
