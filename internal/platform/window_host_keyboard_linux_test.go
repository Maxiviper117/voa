//go:build !android && linux

package platform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeKeyboardContract(t *testing.T) {
	t.Setenv("LC_ALL", "C.UTF-8")
	h := keyHost(t)
	var tick uint32
	const shift, caps, ctrl, alt, num, altGr, group2 = 1, 2, 4, 8, 16, 128, 1 << 13
	press := func(name string, state uint16) {
		t.Helper()
		tick++
		if !h.keyNamed(name, state, true, tick) || !h.keyNamed(name, state, false, tick+1) {
			t.Fatalf("key %s mask %x failed", name, state)
		}
		tick++
	}
	layout := func(l, v, opts string) {
		t.Helper()
		if !h.keyFixture(l, v, opts) {
			t.Fatalf("cannot initialize keymap %s %s", l, v)
		}
	}
	expect := func(want string) []ControlInput {
		t.Helper()
		got, events := collectKeys(t, h)
		if got != want {
			t.Fatalf("commit %q; want %q; events %+v", got, want, events)
		}
		return events
	}
	report := map[string]any{}
	layout("pt", "", "")
	press("AC01", 0)
	press("AC10", 0)
	report["Prefix"] = "aç"
	expect("aç")
	press("BKSL", 0)
	if events := expect(""); len(events) != 0 {
		t.Fatalf("dead key leaked %+v", events)
	}
	press("AC01", 0)
	press("AD09", 0)
	expect("ão")
	report["Portuguese"] = "ação"
	press("AD12", 0)
	press("AD03", 0)
	expect("é")
	report["Acute"] = "é"
	press("AC01", caps)
	press("AC01", caps|shift)
	expect("Aa")
	report["Caps"] = "Aa"
	press("AD12", 0)
	if !h.resetKeyFixture() {
		t.Fatal("focus reset failed")
	}
	press("AD03", 0)
	events := expect("e")
	if len(events) < 2 || events[0].Kind != 8 {
		t.Fatalf("focus reset order %+v", events)
	}
	report["FocusReset"] = "e"
	press("BKSL", 0)
	layout("us", "intl", "")
	press("AC01", 0)
	expect("a")
	report["LayoutReset"] = "a"
	press("AE05", altGr)
	expect("€")
	report["AltGr"] = "€"
	press("AC01", ctrl)
	press("AC01", alt)
	events = expect("")
	if len(events) != 2 || !events[0].Ctrl || events[1].Ctrl {
		t.Fatal("clipboard shortcut modifier", events)
	}
	report["ShortcutText"] = 0
	press("TAB", shift)
	events = expect("")
	if len(events) != 1 || events[0].Kind != 5 || events[0].Key != 9 || !events[0].Shift {
		t.Fatalf("shift-tab %+v", events)
	}
	report["ShiftTab"] = 1
	press("KP1", num)
	expect("1")
	report["Keypad"] = "1"
	tick++
	if !h.keyNamed("AC01", 0, true, tick) || !h.keyNamed("AC01", 0, false, tick+1) || !h.keyNamed("AC01", 0, true, tick+1) || !h.keyNamed("AC01", 0, false, tick+2) {
		t.Fatal("repeat sequence failed")
	}
	events = expect("aa")
	if len(events) != 4 || events[0].Repeat || !events[2].Repeat {
		t.Fatalf("repeat %+v", events)
	}
	report["Repeat"] = 1
	layout("us,ru", ",", "")
	press("AC01", group2)
	expect("ф")
	report["Group"] = "ф"
	if dir := os.Getenv("VOA_KEYBOARD_REPORT"); dir != "" {
		data, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "keyboard.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
