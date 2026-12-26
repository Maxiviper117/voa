//go:build !android && (linux || (windows && amd64))

package platform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
)

func TestNativePointerContract(t *testing.T) {
	h := keyHost(t)
	h.changed(true)
	send := func(kind int, typ scene.PointerType, id uint64, x, y float64) {
		t.Helper()
		if !h.pointerFixture(kind, typ, id, x, y) {
			t.Fatal("native pointer fixture rejected")
		}
	}
	read := func(latest bool) ControlInput {
		t.Helper()
		e, err := h.poll(0, latest)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	expect := func(kind int, id uint64, primary bool) ControlInput {
		t.Helper()
		e := read(true)
		if e.Kind != kind || e.PointerID != id || e.Primary != primary {
			t.Fatalf("event %+v want kind=%d id=%d primary=%t", e, kind, id, primary)
		}
		return e
	}
	report := map[string]any{}
	// Normal release outside the original window must not lose capture or
	// be followed by a cancel when Windows reports capture change.
	send(7, scene.PointerMouse, 1, 10, 10)
	send(6, scene.PointerMouse, 1, 100, 100)
	send(6, scene.PointerMouse, 1, 410.25, 320.5)
	send(2, scene.PointerMouse, 1, 410.25, 320.5)
	send(11, scene.PointerMouse, 1, 0, 0)
	expect(7, 1, true)
	if e := expect(6, 1, true); e.X != 410.25 || e.Y != 320.5 {
		t.Fatalf("latest drag %+v", e)
	}
	if e := expect(2, 1, true); e.X != 410.25 || e.Y != 320.5 {
		t.Fatalf("outside release %+v", e)
	}
	expect(0, 0, false)
	report["NormalRelease"] = 1
	// Lost capture followed by duplicate loss and stale release must yield
	// exactly one cancel and no release/click.
	send(7, scene.PointerMouse, 1, 20, 20)
	send(11, scene.PointerMouse, 1, 0, 0)
	send(11, scene.PointerMouse, 1, 0, 0)
	send(2, scene.PointerMouse, 1, 20, 20)
	expect(7, 1, true)
	expect(11, 1, true)
	expect(0, 0, false)
	report["Cancel"] = 1
	report["StaleRelease"] = 0
	send(7, scene.PointerTouch, 10, 10, 10)
	send(7, scene.PointerTouch, 20, 20, 20)
	send(6, scene.PointerTouch, 10, 30, 30)
	send(6, scene.PointerTouch, 10, 31, 31)
	send(6, scene.PointerTouch, 20, 40, 40)
	send(6, scene.PointerTouch, 10, 32, 32)
	send(2, scene.PointerTouch, 10, 32, 32)
	send(6, scene.PointerTouch, 20, 50, 50)
	send(2, scene.PointerTouch, 20, 50, 50)
	expect(7, 10, true)
	expect(7, 20, false)
	if e := expect(6, 10, true); e.X != 31 {
		t.Fatalf("first contact %+v", e)
	}
	expect(6, 20, false)
	expect(6, 10, true)
	expect(2, 10, true)
	expect(6, 20, false)
	expect(2, 20, false)
	expect(0, 0, false)
	report["Identity"] = 1
	report["NoPromotion"] = 1
	send(7, scene.PointerPen, 42, 10, 10)
	send(7, scene.PointerTouch, 30, 11, 11)
	send(8, scene.PointerMouse, 1, 0, 0)
	send(2, scene.PointerPen, 42, 25, 25)
	expect(7, 42, true)
	expect(7, 30, false)
	expect(11, 30, false)
	expect(11, 42, true)
	expect(8, 0, false)
	expect(0, 0, false)
	report["FocusCancel"] = 2
	for c := CursorDefault; c <= CursorHand; c++ {
		if !h.setCursor(c) || h.cursorFixture() != c {
			t.Fatalf("cursor %d", c)
		}
	}
	if h.setCursor(255) || h.cursorFixture() != CursorHand {
		t.Fatal("invalid cursor changed state")
	}
	report["Cursors"] = 12
	// Wake/teardown regression: release a fresh contact exactly once.
	send(7, scene.PointerTouch, 10, 0, 0)
	send(2, scene.PointerTouch, 10, 5, 5)
	expect(7, 10, true)
	expect(2, 10, true)
	expect(0, 0, false)
	report["FreshContact"] = 1
	if dir := os.Getenv("VOA_POINTER_REPORT"); dir != "" {
		data, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "pointer.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
