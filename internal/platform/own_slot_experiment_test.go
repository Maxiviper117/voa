//go:build !android && (linux || (windows && amd64))

package platform

import (
	"fmt"
	"math/rand"
	"os"
	"reflect"
	"slices"
	"testing"
	"unicode/utf8"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/style"
)

func TestOwnBorrowedShaping(t *testing.T) {
	if os.Getenv("VOA_PACKED_ORACLE") == "" {
		t.Skip("VOA_PACKED_ORACLE=1")
	}
	w, e := Open("borrowed shaping", 64, 64)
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
	var scratch []glyphItem
	examples := []string{"Task 1234567", "AVATAR", "office", "fi ffi fl", "Olá João", "e\u0301a\u0308", "العربية", "עברית", "日本語", "한국어", "नमस्ते", "👩‍💻", "a\u200db", "0.00%", "10 000 000", "😀", "قهوة", "ⅣⅨ", "WAVY", "  ", "A\u0301\u0327", "👨‍👩‍👧‍👦"}
	keys := []fontKey{{size: 12}, {size: 14}, {size: 19, bold: true}, {size: 32}, {size: 14, mono: true}, {size: 16, bold: true, mono: true}}
	rng := rand.New(rand.NewSource(772))
	for i := range 5000 {
		k := keys[i%len(keys)]
		text := fmt.Sprintf("%s %d %s", examples[i%len(examples)], rng.Intn(10000000), examples[(i+3)%len(examples)])
		want, e := a.shape(k, text)
		if e != nil {
			t.Fatal(e)
		}
		var raw []byte
		if i%2 == 0 {
			raw = []byte(text)
			text = ""
		}
		got, e := p.shapeBorrowed(a, k, text, raw, scratch)
		if e != nil {
			t.Fatal(e)
		}
		if !reflect.DeepEqual(want, got) {
			t.Fatal(i, "borrowed shaping mismatch")
		}
		scratch = got.glyphs[:0]
	}
	t.Log("5,000 exact borrowed UTF-8 shaping comparisons, mixed fonts and scripts")
}
func TestOwnSlotGeneralText(t *testing.T) {
	if os.Getenv("VOA_PACKED_ORACLE") == "" {
		t.Skip("VOA_PACKED_ORACLE=1")
	}
	w, e := Open("slot pixel oracle", 384, 44)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	a, e := NewAtlasRenderer(w)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	ref := NewOwnPainter(a)
	defer ref.Close()
	p := NewOwnPainter(a)
	p.EnablePooledShaping()
	defer p.Close()
	s, e := style.ParseClasses("text-sm rounded-lg px-3 border border-slate-700 bg-slate-950")
	if e != nil {
		t.Fatal(e)
	}
	bounds := Rect{X: 1.25, Y: 2.5, W: 375.5, H: 40}
	n := &Node{Kind: "input", Style: s, Bounds: bounds, Caret: -1}
	base, e := ref.CompileLaidOut(n, nil)
	if e != nil {
		t.Fatal(e)
	}
	var scratch OwnSlotScratch
	var out []ownraster.Command
	surfaces := []*ownraster.Surface{ownraster.New(384, 44), ownraster.New(384, 44)}
	comparisons := 0
	for _, text := range []string{"", "hello", "11.15%", "AVATAR", "office ffi", "e\u0301", "Olá João", "العربية", "עברית", "日本語", "한국어", "नमस्ते", "👩‍💻", "A\u0301\u0327", "👨‍👩‍👧‍👦"} {
		for i := -1; i <= utf8.RuneCountInString(text); i++ {
			n.Label = text
			n.Caret = i
			cmds, e := ref.CompileLaidOut(n, nil)
			if e != nil {
				t.Fatal(e)
			}
			out, e = p.EmitSlot(out[:0], n, text, nil, i, &scratch)
			if e != nil {
				t.Fatal(e)
			}
			surfaces[0].Clear(0x123456)
			surfaces[1].Clear(0x123456)
			surfaces[0].Paint(cmds, &ref.Corners)
			surfaces[1].Paint(base, &p.Corners)
			surfaces[1].Paint(out, &p.Corners)
			if !slices.Equal(surfaces[0].Pixels, surfaces[1].Pixels) {
				t.Fatalf("text %q caret %d mismatch", text, i)
			}
			comparisons++
		}
	}
	t.Logf("%d exact pixel comparisons including partial caret, fractional bounds and Unicode", comparisons)
}
