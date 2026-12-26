//go:build !android && (linux || (windows && amd64))

package platform

import (
	"encoding/json"
	"github.com/Maxiviper117/voa/internal/scene"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestNativeIMEContract(t *testing.T) {
	h := keyHost(t)
	h.changed(true)
	start := func() bool { return h.imeFixture(1, "") }
	commit := func(v string) bool { return h.imeFixture(2, v) }
	set := func(session, g uint64) {
		t.Helper()
		if !h.imeFocus(scene.IMEFocus{Session: session, Generation: g, Caret: scene.Rect{X: 20, Y: 35, W: 2, H: 17}}) {
			t.Fatal("invalid IME focus")
		}
	}
	if start() || commit("no editor") {
		t.Fatal("unfocused commit")
	}
	set(1, 1)
	if !start() {
		t.Fatal("start")
	}
	set(1, 2)
	if commit("retired selection") {
		t.Fatal("retired generation")
	}
	if !start() || !h.imeFixture(3, "") || commit("canceled") {
		t.Fatal("canceled composition")
	}
	if !start() || commit(strings.Repeat("a", scene.MaxClipboardBytes+1)) {
		t.Fatal("oversized result")
	}
	if !h.imeFixture(3, "") || !start() {
		t.Fatal("restart")
	}
	text := strings.Repeat("日本語 😀", 100)
	if !commit(text) || commit("duplicate") {
		t.Fatal("single commit route")
	}
	set(2, 3)
	if !start() || !commit("ação") {
		t.Fatal("new context")
	}
	for i, want := range []string{text, "ação"} {
		e, err := h.poll(0, false)
		if err != nil || e.Kind != scene.IMECommitKind || e.Text != want || e.IMEGeneration != uint64(i+2) || e.IMESerial != uint64(i+1) {
			t.Fatal(i, e.Kind, e.IMEGeneration, e.IMESerial, len(e.Text), err)
		}
	}
	set(0, 0)
	if start() || commit("blurred") {
		t.Fatal("lost focus")
	}
	if got, err := h.poll(0, false); err != nil || got.Kind != 0 {
		t.Fatal(got, err)
	}
	if dir := os.Getenv("VOA_IME_REPORT"); dir != "" {
		data, _ := json.Marshal(map[string]any{"Unfocused": 0, "Retired": 0, "Canceled": 0, "Oversize": 0, "Duplicate": 0, "Results": 2, "Bytes": len(text), "Blurred": 0})
		if err := os.WriteFile(filepath.Join(dir, "ime.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPortableIMEHostRoundTrip(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := newNativeHostFixture(320, 240)
	if h == nil {
		t.Fatal("host fixture")
	}
	defer h.close()
	h.changed(true)
	caret := scene.AndroidCommitCaret(-1)
	for i, u := range []scene.IMEUpdate{
		{CommitPresent: true, CommitCaret: &caret},
		{Commit: strings.Repeat("😀é", 20), CommitCaret: &caret, Preedit: scene.IMEPreedit{Text: "日本", CursorBegin: 3, CursorEnd: 6}},
		{ContextRevision: 81, Commit: "é", Replace: scene.IMEByteRange{Present: true, Start: 1, End: 5}, Mark: scene.IMEByteRange{Present: true, Start: 0, End: 3}, Selection: scene.IMEByteSelection{Present: true, Cursor: 0, Anchor: 3}},
		{ContextRevision: 82, Mark: scene.IMEByteRange{Present: true, Start: 1, End: 5}},
		{ContextRevision: 83, Mark: scene.IMEByteRange{Present: true, Start: 1, End: 5}, ExplicitEmptyPreedit: true, VisualSelection: scene.IMEByteSelection{Present: true, Cursor: 2, Anchor: 1}},
		{ContextRevision: 84, Mark: scene.IMEByteRange{Present: true, Start: 1, End: 5}, Preedit: scene.IMEPreedit{Text: "日本"}, VisualSelection: scene.IMEByteSelection{Present: true, Cursor: 8, Anchor: 7}},
	} {
		e := ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: 2, IMESerial: uint64(i + 1), IMEUpdate: u}
		if !h.inject(e) {
			t.Fatal("inject")
		}
		got, err := h.poll(0, false)
		if err != nil || got.Kind != e.Kind || got.IMEGeneration != e.IMEGeneration || got.IMESerial != e.IMESerial || !reflect.DeepEqual(got.IMEUpdate, u) {
			t.Fatal(got, err)
		}
	}
}
