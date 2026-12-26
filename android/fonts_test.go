package android

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestAndroidBundledFontContract(t *testing.T) {
	src, err := os.ReadFile("../tools/android/example/fonts/voa-fixture.ttf")
	if err != nil {
		t.Fatal(err)
	}
	orig := bytes.Clone(src)
	var r fontRegistry
	check := func(ok bool, name string) {
		t.Helper()
		if !ok {
			t.Fatal(name)
		}
	}
	report := map[string]int{}
	record := func(name string, ok bool) { check(ok, name); report[name] = 1 }
	record("Register", r.register("app:brand", []FontFace{{Data: src}}) == nil)
	src[0] ^= 0xff
	record("Immutable", bytes.Equal(r.families["app:brand"][0].Data, orig))
	record("Duplicate", r.register("app:brand", []FontFace{{Data: orig}}) != nil)
	record("Namespace", r.register("sans-serif", []FontFace{{Data: orig}}) != nil)
	record("Malformed", r.register("app:other", []FontFace{{Data: src}}) != nil)
	record("Index", r.register("app:other", []FontFace{{Data: orig, TTCIndex: 1}}) != nil)
	record("Atomic", r.register("app:other", []FontFace{{Data: orig}, {Data: []byte{1}}}) != nil && len(r.families) == 1 && r.size == len(orig))
	oversized := make([]byte, maxFontFaceBytes+1)
	copy(oversized, orig)
	record("Size", r.register("app:other", []FontFace{{Data: oversized}}) != nil)
	record("Second", r.register("app:second", []FontFace{{Data: orig}}) == nil)
	var wg sync.WaitGroup
	wires := make([][]byte, 20)
	for i := range wires {
		wg.Add(1)
		go func(i int) { defer wg.Done(); wires[i] = r.freeze() }(i)
	}
	wg.Wait()
	wire := wires[0]
	for _, w := range wires {
		check(bytes.Equal(w, wire), "concurrent freeze")
	}
	record("Concurrent", len(wire) > 0 && binary.LittleEndian.Uint32(wire) == 2)
	record("Frozen", r.register("app:late", []FontFace{{Data: orig}}) != nil && bytes.Equal(r.freeze(), wire))
	record("Wire", bytes.Contains(wire, orig) && bytes.Contains(wire, []byte("app:brand")) && bytes.Contains(wire, []byte("app:second")))
	if dir := os.Getenv("VOA_ANDROID_BUNDLED_FONT_REPORT"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(report)
		if err := os.WriteFile(filepath.Join(dir, "bundled-font.json"), data, 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "font-wire.bin"), wire, 0644); err != nil {
			t.Fatal(err)
		}
	}
}
