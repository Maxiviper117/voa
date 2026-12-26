//go:build !android && (linux || (windows && amd64))

package platform

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/glyphatlas"
	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/style"
)

func pagedSpan(text string, size, x, baseline float64, color style.Color, bounds image.Rectangle) PagedTextSpan {
	return PagedTextSpan{Text: text, Style: style.Style{Size: size, FG: color}, X: x, Baseline: baseline, Clip: bounds, Opacity: 255}
}

func pagedSpecimen(w, h int) []PagedTextSpan {
	full := image.Rect(24, 12, w-22, h-12)
	rows := []PagedTextSpan{
		pagedSpan("Native typography / paged R8 atlas", 32, 32, 51, 0x111b2c, full),
		pagedSpan("Generation-safe pages • real coverage masks • ordered pressure flushes", 16, 32, 82, 0x516079, full),
		pagedSpan("Office / AVATAR   0123456789   € 1,337.58", 26, 32.25, 134, 0x111b2c, full),
		pagedSpan("Português — Olá, coração, eficiência. Français — café, élève, début.", 18, 32.75, 176, 0x283a55, full),
		pagedSpan("Ελληνικά — Γειά σου κόσμε!    Русский — Мир нативного текста", 19, 32, 219, 0x283a55, full),
		pagedSpan("العربية — مرحبا بالعالم    עברית — שלום עולם", 24, 32.5, 265, 0x283a55, full),
		pagedSpan("日本語：こんにちは世界   中文：你好世界   한국어: 안녕하세요", 22, 32.25, 313, 0x283a55, full),
		pagedSpan("हिन्दी — नमस्ते दुनिया   فارسی — سلام دنیا", 22, 32.75, 359, 0x283a55, full),
		pagedSpan("Quarter-pixel placement   |   UI text / 12px", 12, 32.25, 406, 0x33445a, full),
		pagedSpan("Quarter-pixel placement   |   UI text / 12px", 12, 32.75, 424, 0x33445a, full),
		pagedSpan("0123456789  + 0.12345678  −38.50  |  INV-024012", 16, 32.5, 462, 0x33445a, full),
		pagedSpan("Light on dark / the same immutable coverage", 20, 48.25, 543, 0xf7f9ff, full),
		pagedSpan("No stale references, even when former page addresses are reused.", 14, 48.75, 569, 0xbfcce4, full),
	}
	rows[0].Style.Bold = true
	rows[10].Style.Mono = true
	return rows
}

type directGlyphOracle struct {
	renderer *AtlasRenderer
	masks    map[atlasKey]glyphatlas.Mask
	bytes    int
	linear   bool
	decode   [256]uint16
	encode   [65536]uint8
}

// Build the analytic transfer functions independently of ownraster's LUT
// generator and quantize the reference to the specified Q0.16 contract.
func (o *directGlyphOracle) enableLinear() {
	o.linear = true
	for i := range o.decode {
		v := float64(i) / 255
		if v < .04045 {
			v = v / 12.92
		} else {
			v = math.Pow((v+.055)/1.055, 2.4)
		}
		o.decode[i] = uint16(math.Floor(.5 + v*65535))
	}
	for i := range o.encode {
		v := float64(i) / 65535
		if v < .0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1./2.4) - .055
		}
		o.encode[i] = uint8(math.Floor(.5 + v*255))
	}
}
func (o *directGlyphOracle) paint(surface *ownraster.Surface, spans []PagedTextSpan) error {
	if o.masks == nil {
		o.masks = make(map[atlasKey]glyphatlas.Mask)
	}
	bounds := image.Rect(0, 0, surface.W, surface.H)
	for _, span := range spans {
		clip := span.Clip.Intersect(bounds)
		if clip.Empty() || span.Opacity == 0 {
			continue
		}
		k := fontKeyFor(span.Style)
		run, err := o.renderer.shape(k, span.Text)
		if err != nil {
			return err
		}
		for _, glyph := range run.glyphs {
			key, x, y := glyphPosition(k, glyph, span.X, span.Baseline)
			mask, ok := o.masks[key]
			if !ok {
				mask, err = nativeCoverageMask(o.renderer, key)
				if err != nil {
					return err
				}
				o.masks[key] = mask
				o.bytes += len(mask.Coverage)
			}
			x, y = x+mask.Left, y+mask.Top
			// Independent dense RGB source-over, no atlas, no row callback,
			// no run batching and no SIMD. Preserve glyphs' original order.
			for j := 0; j < mask.Height; j++ {
				yy := y + j
				if yy < clip.Min.Y || yy >= clip.Max.Y {
					continue
				}
				for i := 0; i < mask.Width; i++ {
					xx := x + i
					if xx < clip.Min.X || xx >= clip.Max.X {
						continue
					}
					alpha := (uint32(mask.Coverage[j*mask.Stride+i])*uint32(span.Opacity) + 127) / 255
					if alpha == 0 {
						continue
					}
					pos := yy*surface.W + xx
					d, src := surface.Pixels[pos], uint32(span.Style.FG)
					result := uint32(0xff000000)
					for shift := 0; shift < 24; shift += 8 {
						sc, dc := (src>>shift)&255, (d>>shift)&255
						component := (sc*alpha + dc*(255-alpha) + 127) / 255
						if o.linear && alpha != 255 {
							q16 := (uint32(o.decode[sc])*alpha + uint32(o.decode[dc])*(255-alpha) + 127) / 255
							component = uint32(o.encode[q16])
						}
						result |= component << shift
					}
					surface.Pixels[pos] = result
				}
			}
		}
	}
	return nil
}

func pagedBackground(surface *ownraster.Surface) {
	surface.Clear(0xf4f6fa)
	surface.Fill(ownraster.Rect{X: 24, Y: 95, W: 1120, H: 400}, 0xffffff)
	surface.Fill(ownraster.Rect{X: 24, Y: 501, W: 1120, H: 91}, 0x18263f)
}

func stressPagedSpans(frame, width, height int) []PagedTextSpan {
	full := image.Rect(21, 5, width-14, height-6)
	labels := []string{
		"AVATAR office 0123456789 @#&%$ £€", "Português: coração eficiência rápido ação", "Français: à bientôt élève forêt café",
		"Ελληνικά γράμματα καλημέρα κόσμε", "Русские буквы текст мир сегодня", "العربية العالم مرحبا باللغة العربية", "עברית שלום עולם ממשק משתמש",
		"日本語漢字東京大阪京都北海道文字", "中文汉字北京上海广州深圳天你好", "한국어 한글 가나다라 안녕하세요",
		"नमस्ते हिन्दी लेखन पाठ दुनिया", "ไทย ภาษาไทย สวัสดี โลก",
	}
	sizes := []float64{12, 14, 18, 22, 26}
	out := []PagedTextSpan{pagedSpan(fmt.Sprintf("Paged glyph pressure / frame %03d", frame), 22, 32, 36, 0x12263e, full)}
	for i, label := range labels {
		runes := []rune(label)
		shift := (frame + i*3) % len(runes)
		text := string(runes[shift:]) + " " + string(runes[:shift])
		st := pagedSpan(text, sizes[(frame+i)%len(sizes)], 27+float64((frame+i)%4)/4, 66+float64(i*42), style.Color(0x1a2b43+uint32(i)*0x020503), full)
		st.Style.Bold = i%3 == 0
		st.Opacity = uint8(175 + i%5*20)
		out = append(out, st)
	}
	// Deliberate translucent overlap across batch flushes and partial clips.
	x := 350 + float64(frame%4)/4
	out = append(out,
		pagedSpan("OVERLAP office", 26, x, 66, 0xd93b53, image.Rect(360, 40, 530, 88)),
		pagedSpan("OVERLAP office", 26, x+3.5, 69, 0x1646c9, image.Rect(378, 48, 550, 89)))
	out[len(out)-2].Opacity = 127
	out[len(out)-1].Opacity = 151
	// One intentionally oversize glyph must paint directly, without losing or
	// reordering the preceding and following translucent glyphs.
	if frame%9 == 0 {
		out = append(out,
			pagedSpan("W", 220, 900.25, 440, 0x7d4bba, image.Rect(930, 320, width-20, 460)),
			pagedSpan("after", 18, 936, 437, 0x183b7e, full))
		out[len(out)-2].Opacity = 83
	}
	return out
}

func requirePagedEqual(t *testing.T, got, want *ownraster.Surface, frame int) {
	t.Helper()
	if slices.Equal(got.Pixels, want.Pixels) {
		return
	}
	for i, v := range got.Pixels {
		if v != want.Pixels[i] {
			t.Fatalf("frame=%d pixel=(%d,%d) got=%08x want=%08x", frame, i%got.W, i/got.W, v, want.Pixels[i])
		}
	}
}

func TestNativePagedGlyphAtlas(t *testing.T) {
	dir := os.Getenv("VOA_PAGED_ATLAS_CAPTURE")
	if dir == "" {
		t.Skip("set VOA_PAGED_ATLAS_CAPTURE for native font/atlas experiment")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	const width, height = 1168, 620
	w, err := Open("Native paced R8 glyph atlas", width, height)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	a, err := NewAtlasRenderer(w)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	p, err := NewPagedGlyphPainter(a, glyphatlas.Config{Width: 128, Height: 128, MaxPages: 3, Padding: 1})
	if err != nil {
		t.Fatal(err)
	}
	modes := ownraster.AvailableSIMD()
	p.Mode = modes[len(modes)-1]
	canvas, reference := ownraster.New(width, height), ownraster.New(width, height)
	oracle := directGlyphOracle{renderer: a}

	spans := pagedSpecimen(width, height)
	pagedBackground(canvas)
	pagedBackground(reference)
	cold, err := p.Paint(canvas, spans)
	if err != nil {
		t.Fatal(err)
	}
	if err := oracle.paint(reference, spans); err != nil {
		t.Fatal(err)
	}
	requirePagedEqual(t, canvas, reference, -1)
	out, err := os.Create(filepath.Join(dir, "paged-glyphs.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(out, canvas.Image()); err != nil {
		out.Close()
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("native specimen: %+v", cold)

	prev := slices.Clone(canvas.Pixels)
	var flushes, pressure, fallback, glyphs int
	start := time.Now()
	for frame := 0; frame < 48; frame++ {
		spans := stressPagedSpans(frame, width, height)
		canvas.Clear(0xf7f7fa)
		reference.Clear(0xf7f7fa)
		st, err := p.Paint(canvas, spans)
		if err != nil {
			t.Fatalf("frame %d: %v", frame, err)
		}
		if err := oracle.paint(reference, spans); err != nil {
			t.Fatalf("reference frame %d: %v", frame, err)
		}
		requirePagedEqual(t, canvas, reference, frame)
		if slices.Equal(prev, canvas.Pixels) {
			t.Fatalf("unchanged stress frame %d", frame)
		}
		copy(prev, canvas.Pixels)
		flushes += st.Flushes
		pressure += st.PressureFlushes
		fallback += st.DirectFallbacks
		glyphs += st.Glyphs
		if st.Cache.Bytes > 128*128*3 || st.Cache.PreparedPins != 0 || st.Cache.FlightPins != 0 {
			t.Fatalf("budget or lease leak on frame %d: %+v", frame, st)
		}
		if frame%5 == 0 {
			if err := p.ValidateAtlas(); err != nil {
				t.Fatal(err)
			}
		}
	}
	st := p.cache.Stats()
	if pressure < 30 || fallback == 0 || st.Evictions < 30 {
		t.Fatal("did not exercise budget or oversize: ", pressure, fallback, st)
	}
	t.Logf("48 changing native frames, %d glyphs, %d ordered flushes, %d pressure flushes, %d oversized/direct fallback glyphs, wall=%v", glyphs, flushes, pressure, fallback, time.Since(start))
	t.Logf("R8 page cache %+v; independent raw per-mask oracle %d masks / %d bytes (metadata excluded)", st, len(oracle.masks), oracle.bytes)

	// A sufficiently large budget should hit every mask on a repeated frame.
	warm, err := NewPagedGlyphPainter(a, glyphatlas.Config{Width: 512, Height: 512, MaxPages: 3, Padding: 1})
	if err != nil {
		t.Fatal(err)
	}
	warm.Mode = p.Mode
	canvas.Clear(0xf4f6fa)
	first, err := warm.Paint(canvas, spans)
	if err != nil {
		t.Fatal(err)
	}
	reference.Clear(0xf4f6fa)
	if err := oracle.paint(reference, spans); err != nil {
		t.Fatal(err)
	}
	requirePagedEqual(t, canvas, reference, 49)
	canvas.Clear(0xf4f6fa)
	second, err := warm.Paint(canvas, spans)
	if err != nil {
		t.Fatal(err)
	}
	if second.Cache.Misses != first.Cache.Misses || second.Cache.RasterBytes != first.Cache.RasterBytes || second.Cache.Evictions != first.Cache.Evictions {
		t.Fatal("warm native frame rerasterized", first, second)
	}
	requirePagedEqual(t, canvas, reference, 50)
	t.Logf("warm resident frame: %d hits, 0 raster bytes, %d pages; full pixels match", second.Cache.Hits-first.Cache.Hits, second.Cache.Pages)

	// Select a color-correct paint policy without changing the R8 cache.
	encoded := slices.Clone(canvas.Pixels)
	warm.LinearLight = true
	oracle.enableLinear()
	canvas.Clear(0xf4f6fa)
	reference.Clear(0xf4f6fa)
	linearWarm, e := warm.Paint(canvas, spans)
	if e != nil {
		t.Fatal(e)
	}
	if e = oracle.paint(reference, spans); e != nil {
		t.Fatal(e)
	}
	requirePagedEqual(t, canvas, reference, 51)
	if slices.Equal(encoded, canvas.Pixels) || linearWarm.Cache.Misses != second.Cache.Misses || linearWarm.Cache.RasterBytes != second.Cache.RasterBytes {
		t.Fatal("color policy did not change output or invalidated reusable coverage")
	}
	t.Logf("linear-light policy: %d cache hits, 0 raster bytes, exact independent Q16 output", linearWarm.Cache.Hits-second.Cache.Hits)

	p.LinearLight = true
	pagedBackground(canvas)
	pagedBackground(reference)
	if _, e = p.Paint(canvas, spans); e != nil {
		t.Fatal(e)
	}
	if e = oracle.paint(reference, spans); e != nil {
		t.Fatal(e)
	}
	requirePagedEqual(t, canvas, reference, 52)
	out, e = os.Create(filepath.Join(dir, "paged-glyphs-linear.png"))
	if e != nil {
		t.Fatal(e)
	}
	if e = png.Encode(out, canvas.Image()); e != nil {
		out.Close()
		t.Fatal(e)
	}
	if e = out.Close(); e != nil {
		t.Fatal(e)
	}
	pressure, fallback, glyphs = 0, 0, 0
	for i := 0; i < 24; i++ {
		frame := i + 48
		stress := stressPagedSpans(frame, width, height)
		canvas.Clear(0xf7f7fa)
		reference.Clear(0xf7f7fa)
		st, e := p.Paint(canvas, stress)
		if e != nil {
			t.Fatalf("linear frame %d: %v", frame, e)
		}
		if e = oracle.paint(reference, stress); e != nil {
			t.Fatal(e)
		}
		requirePagedEqual(t, canvas, reference, frame)
		pressure += st.PressureFlushes
		fallback += st.DirectFallbacks
		glyphs += st.Glyphs
		if st.Cache.Bytes > 128*128*3 || st.Cache.PreparedPins != 0 || st.Cache.FlightPins != 0 {
			t.Fatal("linear budget or pins", st)
		}
	}
	if pressure < 15 || fallback == 0 {
		t.Fatal("linear pressure or oversize not exercised", pressure, fallback)
	}
	t.Logf("24 linear-light changing frames, %d glyphs, %d pressure flushes, %d oversize/direct fallbacks, every pixel matches analytic Q16 oracle", glyphs, pressure, fallback)
}
