//go:build !android && (linux || (windows && amd64))

package platform

import (
	"encoding/json"
	"github.com/Maxiviper117/voa/internal/scene"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestNativeClipboardContract(t *testing.T) {
	h := keyHost(t)
	h.changed(true)
	request := func(id uint64, write bool, text string) {
		t.Helper()
		if !h.clipboard(scene.ClipboardRequest{ID: id, Write: write, Text: text}) {
			t.Fatal("clipboard fixture failed")
		}
	}
	read := func(id uint64, ok bool, text string) {
		t.Helper()
		e, err := h.poll(0, true)
		if err != nil || e.Kind != scene.ClipboardResultKind || e.ClipboardID != id || e.ClipboardOK != ok || e.Text != text {
			t.Fatalf("unexpected clipboard result: %d/%d, valid=%t, bytes=%d err=%v", e.Kind, e.ClipboardID, e.ClipboardOK, len(e.Text), err)
		}
	}
	request(1, false, "")
	read(1, false, "")
	text := strings.Repeat("ação😀\r\n世界\t", 1000)
	request(2, true, text)
	read(2, true, "")
	request(3, false, "")
	read(3, true, text)
	request(4, true, "replacement")
	request(5, false, "")
	request(6, true, "newer")
	read(4, true, "")
	read(5, true, "replacement")
	read(6, true, "")
	request(7, true, "")
	read(7, true, "")
	request(8, false, "")
	read(8, true, "")
	if h.clipboard(scene.ClipboardRequest{ID: 9, Write: true, Text: strings.Repeat("a", scene.MaxClipboardBytes+1)}) {
		t.Fatal("oversize admitted")
	}
	if h.clipboard(scene.ClipboardRequest{ID: 10, Write: true, Text: "a\x00b"}) {
		t.Fatal("embedded NUL admitted")
	}
	request(11, true, strings.Repeat("a", scene.MaxClipboardBytes))
	read(11, true, "")
	request(12, false, "")
	read(12, true, strings.Repeat("a", scene.MaxClipboardBytes))
	// Explicit long text injection remains a single event and survives FIFO growth.
	for i := 0; i < 130; i++ {
		if !h.inject(ControlInput{Kind: 4, Text: text}) {
			t.Fatal("queue failed", i)
		}
	}
	for i := 0; i < 130; i++ {
		e, err := h.poll(0, true)
		if err != nil || e.Kind != 4 || e.Text != text {
			t.Fatal("queue text was split or truncated", i, err)
		}
	}
	if e, err := h.poll(0, true); err != nil || e.Kind != 0 {
		t.Fatal("duplicate payload", e.Kind, err)
	}
	if dir := os.Getenv("VOA_CLIPBOARD_REPORT"); dir != "" {
		out, _ := json.Marshal(map[string]any{"NoRead": 1, "UnicodeBytes": len(text), "FIFO": 130, "Snapshot": 1, "Empty": 1, "Oversize": 0, "Nul": 0, "MaxBytes": scene.MaxClipboardBytes})
		if e := os.WriteFile(filepath.Join(dir, "clipboard.json"), out, 0600); e != nil {
			t.Fatal(e)
		}
	}
}

// TestNativeClipboardDesktop requires a disposable OS session. It mutates the
// session clipboard using two native hosts, never a personal desktop.
func TestNativeClipboardDesktop(t *testing.T) {
	if os.Getenv("VOA_CLIPBOARD_DESKTOP") != "1" {
		t.Skip("requires disposable native desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	owner := openNativeHost("Clipboard source", 400, 300)
	if owner == nil {
		t.Fatal("source host unavailable")
	}
	defer owner.close()
	reader := openNativeHost("Clipboard receiver", 400, 300)
	if reader == nil {
		t.Fatal("receiver host unavailable")
	}
	defer reader.close()
	// Drain startup focus changes before the explicit test gesture.
	for i := 0; i < 5; i++ {
		if err := owner.pump(); err != nil {
			t.Fatal(err)
		}
		if err := reader.pump(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Under X11 the payload exceeds the INCR chunk and needs multiple handshakes.
	data := strings.Repeat("ação😀\r\n世界\t", 4000)
	await := func(h *nativeWindowHost, id uint64) ControlInput {
		t.Helper()
		until := time.Now().Add(5 * time.Second)
		for time.Now().Before(until) {
			if err := owner.pump(); err != nil {
				t.Fatal(err)
			}
			if err := reader.pump(); err != nil {
				t.Fatal(err)
			}
			event, err := h.poll(10, false)
			if err != nil {
				t.Fatal(err)
			}
			if event.Kind == scene.ClipboardResultKind && event.ClipboardID == id {
				return event
			}
		}
		t.Fatal("desktop clipboard timed out")
		return ControlInput{}
	}
	if !owner.clipboard(scene.ClipboardRequest{ID: 1, Write: true, Text: data}) || !await(owner, 1).ClipboardOK {
		t.Fatal("OS clipboard ownership failed")
	}
	if !reader.clipboard(scene.ClipboardRequest{ID: 2}) {
		t.Fatal("OS paste request failed")
	}
	if got := await(reader, 2); !got.ClipboardOK || got.Text != data {
		t.Fatalf("desktop roundtrip failed: %t bytes=%d", got.ClipboardOK, len(got.Text))
	}
}
