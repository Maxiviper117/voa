//go:build !android && (linux || (windows && amd64))

package platform

import (
	"fmt"
	"math/rand"
	"os"
	"reflect"
	"testing"
)

func TestOwnPooledShaping(t *testing.T) {
	if os.Getenv("VOA_FAST_ORACLE") == "" {
		t.Skip("VOA_FAST_ORACLE=1")
	}
	w, e := Open("pooled shaping", 64, 64)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	a, e := NewAtlasRenderer(w)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	p := newOwnShapePool()
	defer p.close()
	examples := []string{"Task 1234567", "AVATAR", "office", "fi ffi fl", "Olá João", "e\u0301a\u0308", "العربية", "עברית", "日本語", "한국어", "नमस्ते", "👩‍💻", "a\u200db", "0.00%", "10 000 000", "😀", "قهوة", "ⅣⅨ", "WAVY", "  ", "A\u0301\u0327", "👨‍👩‍👧‍👦"}
	keys := []fontKey{{size: 12}, {size: 14}, {size: 19, bold: true}, {size: 32}, {size: 14, mono: true}, {size: 16, bold: true, mono: true}}
	check := func(k fontKey, text string) {
		t.Helper()
		want, e := a.shape(k, text)
		if e != nil {
			t.Fatal(e)
		}
		got, e := p.shape(a, k, text)
		if e != nil {
			t.Fatal(e)
		}
		if !reflect.DeepEqual(want, got) {
			t.Fatalf("shape mismatch font=%+v %q: %+v != %+v", k, text, want, got)
		}
	}
	for repeat := 0; repeat < 3; repeat++ {
		for _, k := range keys {
			for _, s := range examples {
				check(k, s)
			}
		}
	}
	rng := rand.New(rand.NewSource(2612))
	// Force boundary eviction and interleave faces and sizes to expose FT state.
	for i := 0; i < 5000; i++ {
		k := keys[i%len(keys)]
		check(k, fmt.Sprintf("%s %07d %s", examples[i%len(examples)], rng.Intn(10000000), examples[(i+3)%len(examples)]))
	}
	for _, k := range keys {
		for _, s := range examples {
			check(k, s)
		}
	}
	if len(p.runs) > 4096 {
		t.Fatal("unbounded shape cache")
	}
	t.Log("5,528 pooled shaping comparisons, mixed scripts/sizes, eviction and reuse")
}
