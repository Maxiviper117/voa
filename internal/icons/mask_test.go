package icons

import (
	"bytes"
	"testing"
)

func TestAllEmbeddedMasks(t *testing.T) {
	var c MaskCache
	for _, name := range Names() {
		for _, size := range []int{12, 24, 36, 72, 96} {
			m, e := c.Get(name, size)
			if e != nil {
				t.Fatal(e)
			}
			if m.Glyph || m.Mask.W != size || m.Mask.H != size {
				t.Fatal("bad mask identity")
			}
			var solid, partial, clear int
			for _, x := range m.Mask.Alpha {
				switch x {
				case 0:
					clear++
				case 255:
					solid++
				default:
					partial++
				}
			}
			if solid+partial == 0 || partial == 0 || clear == 0 {
				t.Fatal(name, size, "missing outline/antialias/transparency")
			}
			next, e := c.Get(name, size)
			if e != nil || next != m {
				t.Fatal("cache hit")
			}
		}
	}
	old, e := c.Get("lucide/zap", 24)
	if e != nil {
		t.Fatal(e)
	}
	data := bytes.Clone(old.Mask.Alpha)
	for i := 1; i <= 260; i++ {
		if _, e = c.Get("heroicons/check", i); e != nil {
			t.Fatal(e)
		}
	}
	fresh, e := c.Get("lucide/zap", 24)
	if e != nil || fresh == old || !bytes.Equal(old.Mask.Alpha, data) || !bytes.Equal(fresh.Mask.Alpha, data) {
		t.Fatal("eviction mutated retained mask or raster")
	}
	if c.bytes > 8<<20 || len(c.entries) > 256 {
		t.Fatal("cache budget")
	}
	for _, s := range []int{-1, 0, 1025} {
		if _, e = c.Get("lucide/zap", s); e == nil {
			t.Fatal("invalid size accepted")
		}
	}
	if _, e = c.Get("unknown", 24); e == nil {
		t.Fatal("unknown icon accepted")
	}
}
func TestRejectUnsupportedSVG(t *testing.T) {
	const start = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">`
	for _, child := range []string{
		`<path d="M1 1 C 3 4 5 6 7 8"/>`, `<path d="M1 1 A2 2 0 2 0 4 4"/>`, `<path d="M1 1 L"/>`, `<path d="M1 1 L4 4" transform="scale(2)"/>`, `<path d="M1 1 L4 4" stroke-linejoin="bevel"/>`, `<image href="https://example.com/x"/>`, `<g><path d="M1 1 L4 4"/></g>`, `<path d="M1 1 L4 4">text</path>`,
	} {
		if _, e := raster(start+child+"</svg>", 24); e == nil {
			t.Errorf("accepted %s", child)
		}
	}
}
