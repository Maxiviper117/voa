//go:build !android && (linux || (windows && amd64))

package platform

import (
	"runtime"
	"testing"
	"unicode/utf16"
)

func keyHost(t *testing.T) *nativeWindowHost {
	t.Helper()
	runtime.LockOSThread()
	h := newNativeHostFixture(400, 300)
	if h == nil {
		runtime.UnlockOSThread()
		t.Fatal("native host fixture unavailable")
	}
	t.Cleanup(func() { h.close(); runtime.UnlockOSThread() })
	return h
}

func collectKeys(t *testing.T, h *nativeWindowHost) (string, []ControlInput) {
	t.Helper()
	h.changed(true)
	var result string
	var events []ControlInput
	for i := 0; i < 256; i++ {
		e, err := h.poll(0, false)
		if err != nil {
			t.Fatal(err)
		}
		if e.Kind == 0 {
			return result, events
		}
		if e.Kind == 4 {
			result += e.Text
		}
		events = append(events, e)
	}
	t.Fatal("input queue did not drain")
	return "", nil
}

func TestNativeKeyboardUTF16(t *testing.T) {
	h := keyHost(t)
	for _, u := range utf16.Encode([]rune("ação😀𐐷")) {
		if !h.utf16Fixture(u) {
			t.Fatal("UTF-16 commit failed")
		}
	}
	got, events := collectKeys(t, h)
	if got != "ação😀𐐷" || len(events) != 6 {
		t.Fatalf("commit: %q %+v", got, events)
	}
	for _, u := range []uint16{0xd800, 0xd801, 'x', 0xdc00, 8, 9, 13, 127, 0xd83d} {
		if !h.utf16Fixture(u) {
			t.Fatal("malformed UTF-16 queue failed")
		}
	}
	if !h.resetKeyFixture() || !h.utf16Fixture(0xde00) || !h.utf16Fixture('z') {
		t.Fatal("focus reset failed")
	}
	got, events = collectKeys(t, h)
	if got != "xz" || len(events) != 3 || events[1].Kind != 8 {
		t.Fatalf("focus or malformed UTF-16 leaked: %q %+v", got, events)
	}
}
