package glyphatlas

import (
	"errors"
	"fmt"
	"image"
	"math/rand"
	"slices"
	"testing"
)

func cacheForTest(t testing.TB, width, height, pages int) *Cache[int] {
	t.Helper()
	c, err := New[int](Config{Width: width, Height: height, MaxPages: pages, Padding: 1, MaxEmpty: 8})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func uniform(w, h int, value uint8) Mask {
	pixels := make([]uint8, w*h)
	for i := range pixels {
		pixels[i] = value
	}
	return Mask{Width: w, Height: h, Stride: w, Left: -2, Top: -7, Coverage: pixels}
}

func acquireTest(t testing.TB, b *Batch[int], k int, m Mask) Record {
	t.Helper()
	r, err := b.Acquire(k, func() (Mask, error) { return m, nil })
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func readMask(t testing.TB, f *Flight[int], r Record) []uint8 {
	t.Helper()
	var pixels []uint8
	if err := f.VisitRows(r.Handle, func(_ int, row []uint8) {
		pixels = append(pixels, row...)
	}); err != nil {
		t.Fatal(err)
	}
	return pixels
}

func TestFlightPinsAndStaleGeneration(t *testing.T) {
	c := cacheForTest(t, 16, 16, 1)
	b := c.Begin()
	r := acquireTest(t, b, 1, uniform(14, 14, 37))
	region, err := b.Region(r.Handle)
	if err != nil {
		t.Fatal(err)
	}
	f1, err := b.Submit()
	if err != nil {
		t.Fatal(err)
	}
	f2, err := b.Submit()
	if err != nil {
		t.Fatal(err)
	}
	// Retained batch and two distinct queued submissions each hold a pin.
	if s := c.Stats(); s.PreparedPins != 1 || s.FlightPins != 2 {
		t.Fatal(s)
	}
	before := make([]uint8, 16*16)
	info, err := f1.CopyPage(region.Page, before)
	if err != nil {
		t.Fatal(err)
	}
	b.Close()
	b.Close()
	if _, err := b.Region(r.Handle); !errors.Is(err, ErrLease) {
		t.Fatal("closed preparation still resolves UVs", err)
	}
	for i := 0; i < 2; i++ {
		next := c.Begin()
		_, err := next.Acquire(2, func() (Mask, error) { return uniform(14, 14, 201), nil })
		if !errors.Is(err, ErrPressure) {
			t.Fatal("evicted submitted draw", err)
		}
		next.Close()
		after := make([]uint8, len(before))
		got, err := f2.CopyPage(region.Page, after)
		if err != nil || got != info || !slices.Equal(before, after) {
			t.Fatal("in-flight upload changed", err)
		}
		f1.Complete()
		f1.Complete()
	}
	if _, err := f1.Region(r.Handle); !errors.Is(err, ErrLease) {
		t.Fatal("retired flight resolves", err)
	}
	if !slices.Equal(readMask(t, f2, r), uniform(14, 14, 37).Coverage) {
		t.Fatal("flight did not preserve old texels")
	}
	f2.Complete()
	next := c.Begin()
	newRecord := acquireTest(t, next, 2, uniform(14, 14, 201))
	newRegion, err := next.Region(newRecord.Handle)
	if err != nil {
		t.Fatal(err)
	}
	if newRegion.Page.Index != region.Page.Index || newRegion.Page.Generation != region.Page.Generation+1 || c.Valid(r.Handle) {
		t.Fatal("page reuse did not invalidate generation")
	}
	if err := next.Pin(r.Handle); !errors.Is(err, ErrStale) {
		t.Fatal("stale retained handle accepted", err)
	}
	if _, err := next.Region(r.Handle); !errors.Is(err, ErrStale) {
		t.Fatal("stale retained UV resolved", err)
	}
	flight, err := next.Submit()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := flight.CopyPage(region.Page, before); !errors.Is(err, ErrStale) {
		t.Fatal("copied wrong generation", err)
	}
	next.Close()
	if !slices.Equal(readMask(t, flight, newRecord), uniform(14, 14, 201).Coverage) {
		t.Fatal("new generation texels wrong")
	}
	flight.Complete()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if s := c.Stats(); s.PreparedPins != 0 || s.FlightPins != 0 || s.Evictions != 1 || s.Pressures != 2 {
		t.Fatal(s)
	}
}

func TestPreparedLeaseAndFlightSeal(t *testing.T) {
	c := cacheForTest(t, 32, 32, 1)
	a := c.Begin()
	r := acquireTest(t, a, 1, uniform(4, 4, 123))
	b := c.Begin()
	second := acquireTest(t, b, 2, uniform(5, 4, 24))
	f, err := a.Submit()
	if err != nil {
		t.Fatal(err)
	}
	reg, _ := f.Region(r.Handle)
	info, err := f.PageInfo(reg.Page)
	if err != nil || info.Revision != 2 {
		t.Fatal(info, err)
	}
	// A flight seals unused space too: no concurrent texture writes even
	// though many small glyphs could still fit in the page.
	_, err = b.Acquire(3, func() (Mask, error) { return uniform(3, 3, 250), nil })
	if !errors.Is(err, ErrPressure) {
		t.Fatal("wrote to page while flight active", err)
	}
	hit, err := b.Acquire(1, nil)
	if err != nil || hit != r {
		t.Fatal("in-flight cache hit should be read-only", err)
	}
	f.Complete()
	third := acquireTest(t, b, 3, uniform(3, 3, 250))
	if !c.Valid(r.Handle) || !c.Valid(second.Handle) || !c.Valid(third.Handle) {
		t.Fatal("appending glyph invalidated old prepared UV")
	}
	// Prepared geometry remains replayable across distinct submissions.
	again, err := a.Submit()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := again.PageInfo(reg.Page); err != nil || got.Revision != 3 {
		t.Fatal(got, err)
	}
	if !slices.Equal(readMask(t, again, r), uniform(4, 4, 123).Coverage) {
		t.Fatal("append changed old prepared glyph")
	}
	b.Close()
	a.Close()
	again.Complete()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPageLRUAndForeignLease(t *testing.T) {
	c := cacheForTest(t, 12, 12, 2)
	b := c.Begin()
	r1 := acquireTest(t, b, 1, uniform(10, 10, 11))
	r2 := acquireTest(t, b, 2, uniform(10, 10, 22))
	b.Close()
	b = c.Begin()
	if err := b.Pin(r1.Handle); err != nil {
		t.Fatal(err)
	}
	b.Close()
	b = c.Begin()
	r3 := acquireTest(t, b, 3, uniform(10, 10, 33))
	if !c.Valid(r1.Handle) || c.Valid(r2.Handle) || !c.Valid(r3.Handle) {
		t.Fatal("LRU did not preserve recently used page")
	}
	// Another live handle on an unleased page is not a draw permission.
	if _, err := b.Region(r1.Handle); !errors.Is(err, ErrLease) {
		t.Fatal("resolved unpinned region", err)
	}
	foreign := cacheForTest(t, 12, 12, 2).Begin()
	if err := foreign.Pin(r3.Handle); !errors.Is(err, ErrStale) {
		t.Fatal("cross-cache ABA allowed", err)
	}
	foreign.Close()
	b.Close()
}

func TestMaskValidationAndOwnership(t *testing.T) {
	c := cacheForTest(t, 16, 16, 1)
	b := c.Begin()
	for _, m := range []Mask{
		{Width: -1, Height: 1},
		{Width: 2, Height: 2, Stride: 1, Coverage: []uint8{1, 2, 3, 4}},
		{Width: 2, Height: 2, Stride: 2, Coverage: []uint8{1, 2, 3}},
	} {
		if _, err := b.Acquire(1, func() (Mask, error) { return m, nil }); err == nil {
			t.Fatal("invalid mask accepted", m)
		}
	}
	if _, err := b.Acquire(1, func() (Mask, error) { return uniform(15, 8, 255), nil }); !errors.Is(err, ErrOversize) {
		t.Fatal("oversized mask accepted", err)
	}
	m := Mask{Width: 2, Height: 3, Stride: 4, Left: -1, Top: -9, Coverage: []uint8{12, 22, 99, 99, 33, 44, 99, 99, 55, 66}}
	r := acquireTest(t, b, 1, m)
	clear(m.Coverage)
	if r.Left != -1 || r.Top != -9 || r.Size() != image.Pt(2, 3) {
		t.Fatal(r)
	}
	for k := 2; k < 90; k++ {
		empty := acquireTest(t, b, k, Mask{Left: 1})
		if empty.Size() != (image.Point{}) {
			t.Fatal("empty glyph occupies texels")
		}
	}
	if s := c.Stats(); s.Bytes != 256 || s.LiveMasks != 1 || s.EmptyMasks > 8 || s.RasterBytes != 6 {
		t.Fatal(s)
	}
	f, err := b.Submit()
	if err != nil {
		t.Fatal(err)
	}
	b.Close()
	if got := readMask(t, f, r); !slices.Equal(got, []uint8{12, 22, 33, 44, 55, 66}) {
		t.Fatal(got)
	}
	f.Complete()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSingleRowDoesNotRequireTrailingStridePadding(t *testing.T) {
	c := cacheForTest(t, 16, 16, 1)
	b := c.Begin()
	r := acquireTest(t, b, 1, Mask{Width: 2, Height: 1, Stride: 64, Coverage: []uint8{12, 34}})
	f, err := b.Submit()
	if err != nil {
		t.Fatal(err)
	}
	b.Close()
	if got := readMask(t, f, r); !slices.Equal(got, []uint8{12, 34}) {
		t.Fatal(got)
	}
	f.Complete()
}

func maskForKey(k int) Mask {
	w, h := 1+(k*7)%17, 1+(k*11)%19
	m := Mask{Width: w, Height: h, Stride: w + 2, Left: -(k % 5), Top: -(k % 13), Coverage: make([]uint8, (w+2)*h)}
	for i := range m.Coverage {
		m.Coverage[i] = uint8((i*37 + k*97) % 256)
	}
	return m
}

func denseMask(m Mask) []uint8 {
	out := make([]uint8, 0, m.Width*m.Height)
	for y := 0; y < m.Height; y++ {
		out = append(out, m.Coverage[y*m.Stride:y*m.Stride+m.Width]...)
	}
	return out
}

func TestRandomizedPackingAndRetirement(t *testing.T) {
	type checked struct {
		k int
		r Record
	}
	type queued struct {
		f *Flight[int]
		r []checked
	}
	rng := rand.New(rand.NewSource(6137))
	c := cacheForTest(t, 48, 52, 3)
	var queue []queued
	old := make([]Handle, 0, 2000)
	for frame := 0; frame < 900; frame++ {
		b := c.Begin()
		var accepted []checked
		for i := 0; i < 25; i++ {
			k := rng.Intn(257)
			r, err := b.Acquire(k, func() (Mask, error) { return maskForKey(k), nil })
			if errors.Is(err, ErrPressure) {
				break
			}
			if err != nil {
				t.Fatal(frame, err)
			}
			accepted = append(accepted, checked{k, r})
			old = append(old, r.Handle)
		}
		f, err := b.Submit()
		if err != nil {
			t.Fatal(err)
		}
		b.Close()
		queue = append(queue, queued{f, accepted})
		// Simulate out-of-order completion of independent submissions.
		if len(queue) >= 3 || rng.Intn(3) == 0 {
			j := rng.Intn(len(queue))
			item := queue[j]
			for _, e := range item.r {
				if got, want := readMask(t, item.f, e.r), denseMask(maskForKey(e.k)); !slices.Equal(got, want) {
					t.Fatalf("stale texels after page reuse frame=%d key=%d", frame, e.k)
				}
			}
			item.f.Complete()
			queue = append(queue[:j], queue[j+1:]...)
		}
		if frame%11 == 0 {
			if err := c.Validate(); err != nil {
				t.Fatalf("frame %d: %v", frame, err)
			}
			probe := c.Begin()
			for i := 0; i < 18 && len(old) > 0; i++ {
				h := old[rng.Intn(len(old))]
				err := probe.Pin(h)
				if !c.Valid(h) && !errors.Is(err, ErrStale) {
					t.Fatal("stale random handle accepted", err)
				}
				if c.Valid(h) && err != nil {
					t.Fatal("valid random handle failed", err)
				}
			}
			probe.Close()
		}
	}
	for _, item := range queue {
		for _, e := range item.r {
			if !slices.Equal(readMask(t, item.f, e.r), denseMask(maskForKey(e.k))) {
				t.Fatal("final queued pixels changed")
			}
		}
		item.f.Complete()
	}
	if s := c.Stats(); s.Bytes > 48*52*3 || s.PreparedPins != 0 || s.FlightPins != 0 || s.Evictions < 100 || s.Pressures < 100 {
		t.Fatal("stress did not exercise eviction and pressure", s)
	}
	t.Logf("900 frames / %d accepted acquisitions; stats: %+v", len(old), c.Stats())
}

func BenchmarkAtlasWarmAcquisition(b *testing.B) {
	c := cacheForTest(b, 256, 256, 2)
	init := c.Begin()
	for k := range 400 {
		if _, err := init.Acquire(k, func() (Mask, error) { return maskForKey(k), nil }); err != nil {
			b.Fatal(err)
		}
	}
	init.Close()
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		batch := c.Begin()
		for i := range 200 {
			if _, err := batch.Acquire(i, nil); err != nil {
				b.Fatal(fmt.Errorf("unexpected warm miss: %w", err))
			}
		}
		f, err := batch.Submit()
		if err != nil {
			b.Fatal(err)
		}
		batch.Close()
		f.Complete()
	}
}
