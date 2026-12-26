package androidfont

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/textmask"
)

func words(v ...uint32) []byte {
	b := make([]byte, 4*len(v))
	for i, n := range v {
		binary.LittleEndian.PutUint32(b[4*i:], n)
	}
	return b
}
func fl(x float32) uint32 { return math.Float32bits(x) }
func runWire() []byte {
	// A😀ب: two distinct actual-font identities share glyph number 5.
	// Visual glyph order is intentionally not the order of Unicode scalars.
	return words(fl(18), fl(10), fl(3), 3, 4,
		2, 5, fl(12.25), fl(0), 1, 5, fl(1.25), fl(-1), 1, 8, fl(6), fl(0),
		0, fl(0), fl(0), 1, fl(6), fl(6), 3, fl(18), fl(12), 4, fl(12), fl(18))
}
func maskWire(k MaskKey) []byte {
	a := byte(64*int(k.Face) + int(k.Phase)*8)
	return append(words(3, 2, ^uint32(0), ^uint32(0)), a, 255, 0, 0, a, 255)
}

type fixture struct {
	shapes, rasters int
	fail            bool
}

func (p *fixture) Shape(r Request) (Run, error) { p.shapes++; return DecodeRun(r, runWire()) }
func (p *fixture) Raster(k MaskKey) (Mask, error) {
	p.rasters++
	if p.fail {
		return Mask{}, fmt.Errorf("native failure")
	}
	return DecodeMask(maskWire(k))
}
func TestAndroidFontContract(t *testing.T) {
	report := map[string]bool{}
	require := func(name string, ok bool) {
		t.Helper()
		if !ok {
			t.Fatal(name)
		}
		report[name] = true
	}
	request := Request{Text: "A😀ب", Size: 13}
	codes, e := UTF16(request)
	require("UTF16", e == nil && slices.Equal(codes, []uint16{'A', 0xd83d, 0xde00, 0x0628}))
	run, e := DecodeRun(request, runWire())
	require("Boundaries", e == nil && len(run.Carets) == 4 && run.Carets[0].Byte == 0 && run.Carets[1].Byte == 1 && run.Carets[2].Byte == 5 && run.Carets[3].Byte == 7)
	require("Bidi", run.Carets[2].Primary == 18 && run.Carets[2].Secondary == 12 && run.Glyphs[0].X == 12.25 && run.Glyphs[1].Y == -1)
	require("Faces", run.Glyphs[0].Glyph == run.Glyphs[1].Glyph && run.Glyphs[0].Face != run.Glyphs[1].Face)
	bad := runWire()
	binary.LittleEndian.PutUint32(bad[20+3*16+2*12:], 2)
	_, e = DecodeRun(request, bad)
	require("SurrogateRejected", e != nil)
	bad = runWire()
	binary.LittleEndian.PutUint32(bad[28:], fl(float32(math.NaN())))
	_, e = DecodeRun(request, bad)
	require("NaNRejected", e != nil)
	_, e = DecodeRun(request, runWire()[:len(runWire())-1])
	require("TruncatedRejected", e != nil)
	_, e = DecodeMask(words(16384, 16384, 0, 0))
	require("OversizeRejected", e != nil)
	k := MaskKey{Face: 1, Glyph: 5, Size: 13, Phase: 1}
	m, e := DecodeMask(maskWire(k))
	require("Packing", e == nil && m.Left == -1 && m.Top == -1 && slices.Equal(m.Pixels.Alpha, []byte{72, 255, 0, 0, 72, 255}))
	_, e = DecodeMask(append(maskWire(k), 0))
	require("StrideRejected", e != nil)
	a, e := textmask.ARGB(3, 2, []uint32{72 << 24, 255 << 24, 0, 0, 72 << 24, 255 << 24})
	require("SameDesktopMask", e == nil && slices.Equal(a.Alpha, m.Pixels.Alpha) && a.StorageBytes() == m.Pixels.StorageBytes())
	p := &fixture{}
	c := NewCache(p)
	one, e := c.Raster(k)
	if e != nil {
		t.Fatal(e)
	}
	two, e := c.Raster(k)
	require("CacheHit", e == nil && one.Pixels == two.Pixels && p.rasters == 1)
	k.Face = 2
	other, e := c.Raster(k)
	require("FaceIsolation", e == nil && other.Pixels != one.Pixels && other.Pixels.Alpha[0] != one.Pixels.Alpha[0])
	k.Phase = 2
	phase, e := c.Raster(k)
	require("PhaseIsolation", e == nil && phase.Pixels.Alpha[0] != other.Pixels.Alpha[0])
	k.Size = 14
	larger, e := c.Raster(k)
	require("SizeIsolation", e == nil && larger.Pixels != phase.Pixels)
	p.fail = true
	k.Glyph++
	_, e = c.Raster(k)
	require("FailureRejected", e != nil)
	p.fail = false
	_, e = c.Raster(k)
	require("Retry", e == nil)
	canvas, e := ownraster.NewRetainedCanvas(32, 16)
	if e != nil {
		t.Fatal(e)
	}
	draw := func(x float64) ownraster.CanvasStats {
		canvas.Begin()
		canvas.AddSpans([]ownraster.PixelSpan{{Rect: image.Rect(0, 0, 32, 16), Color: 0xffffff, Alpha: 255}})
		if _, e := c.Draw(canvas, request, x, 9, image.Rect(5, 0, 15, 16), 0x123456); e != nil {
			t.Fatal(e)
		}
		return canvas.Render()
	}
	first := draw(4)
	changed := 0
	outside := 0
	for i, v := range canvas.Surface.Pixels {
		if v&0xffffff != 0xffffff {
			changed++
			if i%32 < 5 || i%32 >= 15 {
				outside++
			}
		}
	}
	require("ClippedPixels", first.Full && changed >= 4 && outside == 0)
	before := append([]uint32(nil), canvas.Surface.Pixels...)
	rasterCount := p.rasters
	second := draw(4)
	require("Idle", second.Pixels == 0 && p.shapes == 1 && p.rasters == rasterCount && slices.Equal(before, canvas.Surface.Pixels))
	// The retained display list owns its mask pointers after cache eviction.
	for i := 1; i <= 4097; i++ {
		_, e := c.Raster(MaskKey{Face: 1, Glyph: uint32(100 + i), Size: 13})
		if e != nil {
			t.Fatal(e)
		}
	}
	require("EvictionBound", len(c.masks) < 4096 && c.bytes <= 24<<20 && one.Pixels.Alpha[0] == 72)
	_ = draw(4)
	require("RetainedPixels", slices.Equal(before, canvas.Surface.Pixels))
	if dir := os.Getenv("VOA_ANDROID_FONT_REPORT"); dir != "" {
		data, e := json.Marshal(report)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "android-font.json"), data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("%d contract checks, %d non-background pixels", len(report), changed)
}
func TestRequestBounds(t *testing.T) {
	for _, r := range []Request{{Text: "\xff", Size: 12}, {Text: "x\ny", Size: 12}, {Text: "x\ty", Size: 12}, {Text: "x\u2029y", Size: 12}, {Text: "x\x00", Size: 12}, {Text: "x", Size: float32(math.NaN())}, {Text: "x", Size: 2048}} {
		if r.Valid() {
			t.Fatal(r)
		}
	}
}
func FuzzDecodeRun(f *testing.F) {
	f.Add(runWire())
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = DecodeRun(Request{Text: "A😀ب", Size: 13}, b) })
}
func FuzzDecodeMask(f *testing.F) {
	f.Add(maskWire(MaskKey{Face: 1}))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = DecodeMask(b) })
}
