//go:build linux && nativewayland

package wayland

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
)

type inputReport struct {
	PointerEvents, CoalescedMotions, Cancelled, KeyEvents, TextEvents, Repeats, LongTextBytes   int
	Wheel, FractionalWheel                                                                      float64
	Compose, Shortcut, AltGr, FocusStopsRepeat, FIFO, Cursor, TouchCancelNoFrame, TouchIDReused bool
}

func TestWaylandSeatContract(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, err := openFixture(320, 240)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	report := inputReport{}
	must := func(ok bool) {
		t.Helper()
		if !ok {
			t.Fatal("input operation failed")
		}
	}
	drain := func(latest bool) []scene.ControlInput {
		t.Helper()
		var events []scene.ControlInput
		for {
			e, ok := h.NextInput(latest)
			if !ok {
				return events
			}
			events = append(events, e)
		}
	}
	must(h.fixturePointer(7, 1, 1, 10, 20))
	must(h.fixturePointer(6, 1, 1, 11, 21))
	must(h.fixturePointer(6, 1, 1, 12, 22))
	must(h.fixturePointer(7, 2, 9, 30, 40))
	must(h.fixturePointer(6, 2, 9, 31, 41))
	must(h.fixturePointer(2, 1, 1, 12, 22))
	must(h.fixturePointer(2, 2, 9, 31, 41))
	got := drain(true)
	if len(got) != 6 || got[0].Kind != 7 || !got[0].Primary || got[1].Kind != 6 || got[1].X != 12 || got[2].PointerType != scene.PointerTouch || got[2].Primary || got[4].Kind != 2 || got[5].Primary {
		t.Fatalf("pointer ordering: %+v", got)
	}
	report.PointerEvents = len(got)
	report.CoalescedMotions = 1
	must(h.fixturePointer(7, 2, 10, 55, 66))
	must(h.fixturePointer(7, 1, 1, 70, 80))
	must(h.fixturePointer(8, 0, 0, 0, 0))
	must(h.fixturePointer(2, 1, 1, 70, 80))
	must(h.fixturePointer(2, 2, 10, 55, 66))
	got = drain(false)
	if len(got) != 5 || got[2].Kind != 11 || got[3].Kind != 11 || got[4].Kind != 8 {
		t.Fatalf("cancel/late release: %+v", got)
	}
	report.Cancelled = 2
	// Protocol cancel is immediate and has no following frame event. Both
	// fingers must terminate without generating click events; the compositor
	// may reuse a numeric contact ID in a fresh gesture.
	must(h.fixturePointer(7, 2, 88, 10, 10))
	must(h.fixturePointer(7, 2, 89, 20, 20))
	h.fixtureTouchCancel()
	must(h.fixturePointer(2, 2, 88, 10, 10))
	must(h.fixturePointer(2, 2, 89, 20, 20))
	got = drain(false)
	if len(got) != 4 || got[2].Kind != 11 || got[3].Kind != 11 {
		t.Fatal("touch cancel requires no frame", got)
	}
	report.TouchCancelNoFrame = true
	must(h.fixturePointer(7, 2, 88, 55, 55))
	must(h.fixturePointer(2, 2, 88, 55, 55))
	got = drain(false)
	if len(got) != 2 || got[0].Kind != 7 || !got[0].Primary || got[1].Kind != 2 || got[1].PointerID != 88 {
		t.Fatal("touch ID reuse", got)
	}
	report.TouchIDReused = true
	must(h.fixtureWheel(10, 20, 15, 1, 120))
	must(h.fixtureWheel(10, 20, 15, 0, 30))
	got = drain(false)
	if len(got) != 2 || got[0].ScrollY != 48 || got[1].ScrollY != 12 || got[0].X != 10 {
		t.Fatal(got)
	}
	report.Wheel, report.FractionalWheel = got[0].ScrollY, got[1].ScrollY
	must(h.fixtureLayout("us", ""))
	must(h.fixtureMods(false, false, false, 0))
	must(h.fixtureKey("AC01", true, 0))
	must(h.fixtureKey("AC01", false, 1))
	got = drain(false)
	if len(got) != 2 || got[0].Key != 'a' || got[1].Text != "a" {
		t.Fatal(got)
	}
	report.KeyEvents++
	report.TextEvents++
	must(h.fixtureMods(true, false, false, 0))
	must(h.fixtureKey("AC01", true, 2))
	must(h.fixtureKey("AC01", false, 3))
	got = drain(false)
	if len(got) != 2 || !got[0].Shift || got[0].Key != 'a' || got[1].Text != "A" {
		t.Fatal(got)
	}
	report.KeyEvents++
	report.TextEvents++
	must(h.fixtureMods(false, true, false, 0))
	must(h.fixtureKey("AC03", true, 4))
	must(h.fixtureKey("AC03", false, 5))
	got = drain(false)
	if len(got) != 1 || !got[0].Ctrl || got[0].Key != 'd' || got[0].Kind != 5 {
		t.Fatal(got)
	}
	report.Shortcut = true
	report.KeyEvents++
	// US international is an actual XKB layout: apostrophe dead accent
	// and e commit one atomic Unicode scalar.
	must(h.fixtureLayout("us", "intl"))
	must(h.fixtureMods(false, false, false, 0))
	must(h.fixtureKey("AC11", true, 6))
	must(h.fixtureKey("AC11", false, 7))
	if events := drain(false); len(events) != 0 {
		t.Fatalf("dead key leaked: %+v", events)
	}
	must(h.fixtureKey("AD03", true, 8))
	must(h.fixtureKey("AD03", false, 9))
	got = drain(false)
	if len(got) != 1 || got[0].Text != "é" {
		t.Fatalf("compose result: %+v", got)
	}
	report.Compose = true
	report.TextEvents++
	// Portuguese AltGr+E must produce a euro sign, not a Ctrl/Alt shortcut.
	must(h.fixtureLayout("pt", ""))
	must(h.fixtureMods(false, false, true, 0))
	must(h.fixtureKey("AD03", true, 10))
	must(h.fixtureKey("AD03", false, 11))
	got = drain(false)
	if len(got) != 2 || got[0].Ctrl || got[1].Text != "€" {
		t.Fatalf("AltGr: %+v", got)
	}
	report.AltGr = true
	report.KeyEvents++
	report.TextEvents++
	// Repeat starts after delay and skips expired slots rather than bursts.
	must(h.fixtureLayout("us", ""))
	must(h.fixtureMods(false, false, false, 0))
	h.fixtureRepeat(20, 200)
	must(h.fixtureKey("AC01", true, 1000))
	drain(false)
	h.fixtureTick(1199)
	if len(drain(false)) != 0 {
		t.Fatal("early repeat")
	}
	h.fixtureTick(1200)
	h.fixtureTick(1475)
	got = drain(false)
	if len(got) != 4 || !got[0].Repeat || !got[2].Repeat || got[1].Text != "a" || got[3].Text != "a" {
		t.Fatal(got)
	}
	report.Repeats = 2
	must(h.fixturePointer(8, 0, 0, 0, 0))
	h.fixtureTick(2000)
	got = drain(false)
	if len(got) != 1 || got[0].Kind != 8 {
		t.Fatal(got)
	}
	report.FocusStopsRepeat = true
	// The same dynamic FIFO is used by real protocol and explicit injection.
	long := "ação 😀 日本語 — abcdefghijklmnopqrstuvwxyz 0123456789"
	must(h.Inject(scene.ControlInput{Kind: 4, Text: long}))
	got = drain(false)
	if len(got) != 1 || got[0].Text != long {
		t.Fatal(got)
	}
	report.LongTextBytes = len(long)
	for i := 0; i < 600; i++ {
		must(h.Inject(scene.ControlInput{Kind: 5, Key: i + 1}))
	}
	got = drain(false)
	if len(got) != 600 {
		t.Fatal(len(got))
	}
	keys := make([]int, len(got))
	want := make([]int, len(got))
	for i, e := range got {
		keys[i] = e.Key
		want[i] = i + 1
	}
	if !slices.Equal(keys, want) {
		t.Fatal("FIFO growth changed ordering")
	}
	report.FIFO = true
	for i := 0; i < 12; i++ {
		must(h.Cursor(i))
	}
	if h.Cursor(12) {
		t.Fatal("invalid cursor accepted")
	}
	report.Cursor = true
	if dir := os.Getenv("VOA_WAYLAND_SEAT_REPORT"); dir != "" {
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "seat.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("%+v", report)
}
