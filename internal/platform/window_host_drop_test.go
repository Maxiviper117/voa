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
)

func TestNativeDropContract(t *testing.T) {
	h := keyHost(t)
	h.changed(true)
	regions := []scene.DropZone{{ID: 1, Revision: 8, Formats: scene.DropText | scene.DropFiles, Bounds: scene.Rect{X: 10, Y: 10, W: 100, H: 100}}, {ID: 2, Revision: 8, Formats: scene.DropText, Bounds: scene.Rect{X: 50, Y: 50, W: 100, H: 100}}}
	if !h.dropZones(regions) {
		t.Fatal("regions rejected")
	}
	no := func(x, y float64, f scene.DropFormat, uri bool, text string) {
		t.Helper()
		if h.dropFixture(x, y, f, uri, text) {
			t.Fatal("unaccepted drop enqueued")
		}
	}
	yes := func(x, y float64, f scene.DropFormat, uri bool, text string) scene.DropEvent {
		t.Helper()
		if !h.dropFixture(x, y, f, uri, text) {
			t.Fatal("drop rejected")
		}
		got, e := h.poll(0, false)
		if e != nil || got.Kind != scene.DropInputKind || got.Drop == nil {
			t.Fatal(got, e)
		}
		return *got.Drop
	}
	no(0, 0, scene.DropText, false, "outside")
	no(60, 60, scene.DropFiles, false, "not accepted by topmost zone")
	text := strings.Repeat("Olá 😀", 100)
	d := yes(60, 60, scene.DropText, false, text)
	if d.ID != 2 || d.Revision != 8 || d.Text != text || d.Serial != 1 {
		t.Fatal(d.ID, d.Revision, d.Serial)
	}
	paths := "/tmp/a\x00/tmp/✓"
	if runtime.GOOS == "windows" {
		paths = "C:\\tmp\\a\x00C:\\tmp\\✓"
	}
	d = yes(20, 20, scene.DropFiles|scene.DropText, false, paths)
	if d.ID != 1 || d.Format != scene.DropFiles || len(d.Files) != 2 || d.Serial != 2 {
		t.Fatal(d)
	}
	no(20, 20, scene.DropText, false, strings.Repeat("a", scene.MaxClipboardBytes+1))
	if !h.dropZones(nil) {
		t.Fatal("clear rejected")
	}
	no(20, 20, scene.DropText, false, "hidden")
	if e, err := h.poll(0, false); err != nil || e.Kind != 0 {
		t.Fatal("unexpected queued event", e.Kind, err)
	}
	if dir := os.Getenv("VOA_DROP_REPORT"); dir != "" {
		out, _ := json.Marshal(map[string]any{"Outside": 0, "Occluded": 0, "Top": 2, "Serial": 2, "Files": 2, "Oversize": 0, "Retired": 0, "TextBytes": len(text)})
		if err := os.WriteFile(filepath.Join(dir, "drop.json"), out, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
