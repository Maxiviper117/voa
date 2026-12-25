//go:build linux && nativewayland

package wayland

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
)

type imeReport struct {
	BeforeEnter, Atomic, PrivateDefault, ActorBarrier, SameSerial, SameGenerationMismatch, DeferredState, MatchingDone, RetiredGeneration, OfferedContext, InvalidDelete, LeaveClears, Reenter, LongPayload, BoundedHistory, XKBUnconsumed, RepeatedState, QueuedBarrier, InvalidContext, Oversize bool
	Enables, Disables, Commits, Batches, Rejected                                                                                                                                                                                                                                                  uint64
}

func TestWaylandIMEContract(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, err := openFixture(320, 240)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	var report imeReport
	noEvent := func() {
		t.Helper()
		if e, ok := h.NextInput(false); ok {
			t.Fatalf("unexpected input %+v", e)
		}
	}
	var last uint64
	batch := func(g uint64, valid bool) scene.IMEUpdate {
		t.Helper()
		e, ok := h.NextInput(false)
		if !ok || e.Kind != scene.IMEUpdateKind || e.IMEGeneration != g || e.IMESerial <= last || e.IMEUpdate.Valid() != valid {
			t.Fatalf("batch %+v %v, expected generation %d valid %v", e, ok, g, valid)
		}
		last = e.IMESerial
		noEvent()
		return e.IMEUpdate
	}
	f := scene.IMEFocus{Session: 1, Generation: 10, Caret: scene.Rect{X: 12, Y: 20, W: 2, H: 17}}
	set := func() {
		t.Helper()
		if !h.IMEFocus(f) {
			t.Fatal("focus failed", f)
		}
	}
	set()
	if h.imeStats().Commits != 0 {
		t.Fatal("committed before enter")
	}
	report.BeforeEnter = true
	h.fixtureIME(1)
	s := h.imeStats()
	if s.Commits != 1 || s.Enables != 1 || s.Generation != 10 || s.Offered || s.X != 12 || s.Y != 20 || s.W != 2 || s.H != 17 {
		t.Fatal(s)
	}
	report.PrivateDefault = true
	serial := s.Serial
	h.fixtureIMEPreedit("日本", 3, 6)
	noEvent()
	h.fixtureIMECommit("語")
	noEvent()
	h.fixtureIMEDone(serial)
	u := batch(10, true)
	if u.Commit != "語" || u.Preedit.Text != "日本" || u.Preedit.CursorBegin != 3 || u.Preedit.CursorEnd != 6 {
		t.Fatal(u)
	}
	report.Atomic = true
	f.Caret.X = 42
	set()
	if h.imeStats().Serial != serial {
		t.Fatal("state overtook actor receipt")
	}
	h.IMEReady()
	s = h.imeStats()
	if s.Serial != serial+1 || s.X != 42 {
		t.Fatal(s)
	}
	report.ActorBarrier = true
	set()
	h.IMEReady()
	if h.imeStats() != s {
		t.Fatal("unchanged state flooded protocol")
	}
	report.RepeatedState = true
	// An older, still-live editor serial is not a duplicate protocol batch.
	h.fixtureIMEPreedit("仮", 3, 3)
	h.fixtureIMEDone(serial)
	if u = batch(10, true); u.Preedit.Text != "仮" {
		t.Fatal(u)
	}
	if !h.imeStats().Mismatch {
		t.Fatal("not marked mismatched")
	}
	report.SameGenerationMismatch = true
	f.Caret.X = 67
	set()
	h.IMEReady()
	if h.imeStats().Serial != s.Serial || h.imeStats().X != 42 {
		t.Fatal("mismatch changed current state")
	}
	report.DeferredState = true
	h.fixtureIMECommit("二")
	h.fixtureIMEDone(serial)
	if u = batch(10, true); u.Commit != "二" {
		t.Fatal(u)
	}
	h.IMEReady()
	report.SameSerial = true
	h.fixtureIMEDone(s.Serial)
	batch(10, true)
	h.IMEReady()
	if s = h.imeStats(); s.Mismatch || s.X != 67 || s.Serial != serial+2 {
		t.Fatal(s)
	}
	report.MatchingDone = true
	// Two protocol batches can arrive in the same dispatch. The second must
	// not be overtaken by geometry/surrounding state from the first receipt.
	h.fixtureIMECommit("first")
	h.fixtureIMEDone(s.Serial)
	h.fixtureIMECommit("second")
	h.fixtureIMEDone(s.Serial)
	for i, want := range []string{"first", "second"} {
		event, ok := h.NextInput(false)
		if !ok || event.Kind != scene.IMEUpdateKind || event.IMEUpdate.Commit != want || event.IMEGeneration != 10 || event.IMESerial <= last {
			t.Fatal(event)
		}
		last = event.IMESerial
		f.Caret.X = 80 + float64(i)
		set()
		if h.imeStats().Serial != s.Serial {
			t.Fatal("queued batch overtaken")
		}
		h.IMEReady()
		if i == 0 && h.imeStats().Serial != s.Serial {
			t.Fatal("first receipt overtook second")
		}
	}
	noEvent()
	if next := h.imeStats(); next.Serial != s.Serial+1 || next.X != 81 {
		t.Fatal(next)
	}
	s = h.imeStats()
	report.QueuedBarrier = true
	// Switch editor with a complete disable/enable pair, including privacy.
	old := s.Serial
	f.Session = 2
	f.Generation = 11
	f.Surrounding = &scene.IMESurrounding{Text: "aé中z", Cursor: 3, Anchor: 3}
	set()
	s = h.imeStats()
	if s.Serial != old+2 || s.Disables != 1 || s.Enables != 2 || !s.Offered || s.Cursor != 3 || s.Anchor != 3 {
		t.Fatal(s)
	}
	h.fixtureIMECommit("stale")
	h.fixtureIMEDone(old)
	noEvent()
	report.RetiredGeneration = true
	h.fixtureIMEDelete(2, 3)
	h.fixtureIMECommit("é")
	h.fixtureIMEPreedit("中", -1, -1)
	noEvent()
	h.fixtureIMEDone(s.Serial)
	if u = batch(11, true); u.DeleteBefore != 2 || u.DeleteAfter != 3 || u.Commit != "é" || u.Preedit.CursorBegin != -1 {
		t.Fatal(u)
	}
	h.IMEReady()
	report.OfferedContext = true
	invalid := f
	invalid.Surrounding = &scene.IMESurrounding{Text: "é", Cursor: 1, Anchor: 0}
	prior := h.imeStats()
	if h.IMEFocus(invalid) || h.imeStats() != prior {
		t.Fatal("invalid UTF-8 boundary sent")
	}
	report.InvalidContext = true

	// Bound deletion by exact context sent for that serial, not arbitrary text.
	h.fixtureIMEDelete(4, 0)
	h.fixtureIMEDone(s.Serial)
	batch(11, false)
	h.IMEReady()
	report.InvalidDelete = true
	h.fixtureIMEPreedit(strings.Repeat("x", 4097), 0, 0)
	h.fixtureIMEDone(s.Serial)
	batch(11, false)
	h.IMEReady()
	report.Oversize = true

	// Both callbacks are copied through the native FIFO, including large UTF-8.
	long := strings.Repeat("日本", 32)
	h.fixtureIMEPreedit(long, len(long), len(long))
	h.fixtureIMECommit(long)
	h.fixtureIMEDone(s.Serial)
	if u = batch(11, true); u.Preedit.Text != long || u.Commit != long {
		t.Fatal("long data corrupted")
	}
	h.IMEReady()
	report.LongPayload = true
	// Client commit history is bounded. An unknown/evicted serial cannot edit.
	for i := 0; i < 70; i++ {
		f.Caret.X = float64(100 + i)
		set()
	}
	s = h.imeStats()
	h.fixtureIMECommit("evicted")
	h.fixtureIMEDone(old + 2)
	noEvent()
	report.BoundedHistory = true
	// Leave clears the composing projection; no requests to the departed surface.
	h.fixtureIMEPreedit("unfinished", 1, 1)
	h.fixtureIME(2)
	if u = batch(11, true); u != (scene.IMEUpdate{}) {
		t.Fatal(u)
	}
	h.IMEReady()
	if state := h.imeStats(); state.Entered || state.Commits != s.Commits {
		t.Fatal(state)
	}
	h.fixtureIMECommit("after leave")
	h.fixtureIMEDone(s.Serial)
	noEvent()
	report.LeaveClears = true
	h.fixtureIME(1)
	state := h.imeStats()
	if state.Serial != s.Serial+1 || !state.Entered || state.Generation != 11 {
		t.Fatal(state)
	}
	h.fixtureIMEDone(s.Serial)
	noEvent()
	report.Reenter = true
	// Compositor-unconsumed key events are still processed through XKB.
	if !h.fixtureLayout("us", "") || !h.fixtureKey("AC01", true, 100) {
		t.Fatal("XKB fixture failed")
	}
	e, ok := h.NextInput(false)
	if !ok || e.Kind != 5 {
		t.Fatal(e)
	}
	e, ok = h.NextInput(false)
	if !ok || e.Kind != 4 || e.Text != "a" {
		t.Fatal(e)
	}
	noEvent()
	report.XKBUnconsumed = true
	// Changing to a private editor disables the old context and refuses deletion.
	f.Generation = 12
	f.Session = 3
	f.Surrounding = nil
	set()
	state = h.imeStats()
	h.fixtureIMEDelete(1, 0)
	h.fixtureIMECommit("x")
	h.fixtureIMEDone(state.Serial)
	batch(12, false)
	h.IMEReady()
	if h.imeStats().Offered {
		t.Fatal("private surrounding exposed")
	}
	f = scene.IMEFocus{}
	set()
	if h.imeStats().Generation != 0 {
		t.Fatal("disable did not retire")
	}
	state = h.imeStats()
	report.Enables, report.Disables, report.Commits, report.Batches, report.Rejected = state.Enables, state.Disables, state.Commits, state.Batches, state.Rejected
	if out := os.Getenv("VOA_WAYLAND_IME_REPORT"); out != "" {
		b, e := json.MarshalIndent(report, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(out, "ime.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("%+v", report)
}

func TestWaylandIMEPrivacyChange(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, err := openFixture(320, 240)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	f := scene.IMEFocus{Session: 1, Generation: 1, Caret: scene.Rect{X: 10, Y: 10, W: 1, H: 16}}
	set := func() {
		t.Helper()
		if !h.IMEFocus(f) {
			t.Fatal("focus failed")
		}
	}
	set()
	h.fixtureIME(1)
	privateSerial := h.imeStats().Serial
	f.Surrounding = &scene.IMESurrounding{Text: "public", Cursor: 6, Anchor: 6}
	set()
	if s := h.imeStats(); s.Serial != privateSerial+2 || !s.Offered {
		t.Fatal(s)
	}
	publicSerial := h.imeStats().Serial
	// A same-generation privacy transition clears the prior composing
	// projection and resets protocol state before the new disclosure.
	if e, ok := h.NextInput(false); !ok || e.IMEUpdate != (scene.IMEUpdate{}) {
		t.Fatal(e)
	}
	h.IMEReady()
	f.Surrounding = nil
	set()
	if s := h.imeStats(); s.Serial != publicSerial+2 || s.Offered {
		t.Fatal(s)
	}
	if e, ok := h.NextInput(false); !ok || e.IMEUpdate != (scene.IMEUpdate{}) {
		t.Fatal(e)
	}
	h.IMEReady()
	h.fixtureIMEDelete(1, 0)
	h.fixtureIMECommit("x")
	h.fixtureIMEDone(publicSerial)
	if e, ok := h.NextInput(false); ok {
		t.Fatal("retired surrounding window was admitted", e)
	}
	h.fixtureIMEDelete(1, 0)
	h.fixtureIMEDone(h.imeStats().Serial)
	if e, ok := h.NextInput(false); !ok || e.IMEUpdate.Valid() {
		t.Fatal("private deletion not rejected", e)
	}
}

func TestPortableIMEWaylandRoundTrip(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, e := openFixture(320, 240)
	if e != nil {
		t.Fatal(e)
	}
	defer h.Close()
	caret := scene.AndroidCommitCaret(0)
	for i, u := range []scene.IMEUpdate{
		{CommitPresent: true, CommitCaret: &caret},
		{Commit: strings.Repeat("😀é", 20), CommitCaret: &caret, Preedit: scene.IMEPreedit{Text: "日本", CursorBegin: 3, CursorEnd: 6}},
		{ContextRevision: 81, Commit: "é", Replace: scene.IMEByteRange{Present: true, Start: 1, End: 5}, Mark: scene.IMEByteRange{Present: true, Start: 0, End: 3}, Selection: scene.IMEByteSelection{Present: true, Cursor: 0, Anchor: 3}},
		{ContextRevision: 82, Mark: scene.IMEByteRange{Present: true, Start: 1, End: 5}},
		{ContextRevision: 83, Mark: scene.IMEByteRange{Present: true, Start: 1, End: 5}, ExplicitEmptyPreedit: true, VisualSelection: scene.IMEByteSelection{Present: true, Cursor: 2, Anchor: 1}},
		{ContextRevision: 84, Mark: scene.IMEByteRange{Present: true, Start: 1, End: 5}, Preedit: scene.IMEPreedit{Text: "日本"}, VisualSelection: scene.IMEByteSelection{Present: true, Cursor: 8, Anchor: 7}},
	} {
		e := scene.ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: 2, IMESerial: uint64(i + 1), IMEUpdate: u}
		if !h.Inject(e) {
			t.Fatal("inject")
		}
		got, ok := h.NextInput(false)
		if !ok || got.Kind != e.Kind || got.IMEGeneration != e.IMEGeneration || got.IMESerial != e.IMESerial || !reflect.DeepEqual(got.IMEUpdate, u) {
			t.Fatal(got)
		}
	}
}
