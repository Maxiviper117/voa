package ownraster

import (
	"image"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"testing"
	"time"
)

func incrementalBlob(x, y, r, phase float64, color uint32, opacity uint8, hole bool) CurveDraw {
	sn, cs := math.Sincos(phase)
	x += sn * r * .35
	y += cs * r * .24
	rr, ry := r*(1+sn*.2), r*(.7+cs*.2)
	cs1 := []CurveCommand{
		{Verb: CurveMove, A: Point{x + rr, y}},
		{CurveCubic, Point{x + rr, y + ry}, Point{x - rr, y + ry}, Point{x - rr, y}},
		{CurveCubic, Point{x - rr, y - ry}, Point{x + rr, y - ry}, Point{x + rr, y}},
		{Verb: CurveClose},
	}
	rule := NonZero
	if hole {
		rule = EvenOdd
		cs1 = append(cs1, CurveCommand{Verb: CurveMove, A: Point{x, y - ry*.4}}, CurveCommand{Verb: CurveLine, A: Point{x + rr*.4, y}}, CurveCommand{Verb: CurveLine, A: Point{x, y + ry*.4}}, CurveCommand{Verb: CurveLine, A: Point{x - rr*.4, y}}, CurveCommand{Verb: CurveClose})
	}
	return CurveDraw{Commands: cs1, Rule: rule, Color: color, Opacity: opacity}
}

func incrementalReference(t *testing.T, f *Surface, model map[uint64]CurveDraw, bg uint32) {
	t.Helper()
	keys := make([]uint64, 0, len(model))
	for k := range model {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	f.Clear(bg)
	for _, k := range keys {
		d := model[k]
		var p Path
		flattenCommands(&p, d.Commands)
		b := pathBounds(&p, f.W, f.H)
		paintMaskDense(f, denseOp{p.PathMask(b, d.Rule), b.Min.X, b.Min.Y, d.Color, d.Opacity})
	}
}

func TestIncrementalGeometryDamage(t *testing.T) {
	const w, h = 173, 131
	for _, mode := range AvailableSIMD() {
		for _, workers := range []int{1, 4} {
			c, e := NewIncrementalGeometry(w, h, 23, workers, 0x101827)
			if e != nil {
				t.Fatal(e)
			}
			model := map[uint64]CurveDraw{}
			ref := New(w, h)
			rng := rand.New(rand.NewSource(1042))
			bg := uint32(0x101827)
			for frame := range 95 {
				old := slices.Clone(c.Frame().Pixels)
				var edits []GeometryEdit
				n := 7
				if frame == 0 {
					n = 32
				}
				for j := range n {
					k := uint64((frame*7 + j*13) % 61)
					d, ok := model[k]
					switch {
					case ok && (frame+j)%9 == 0:
						edits = append(edits, GeometryEdit{Key: k, Kind: GeometryRemove})
						delete(model, k)
					case ok && (frame+j)%4 == 0:
						d.Color = uint32(rng.Intn(1 << 24))
						d.Opacity = uint8(rng.Intn(256))
						edits = append(edits, GeometryEdit{Key: k, Kind: GeometryRestyle, Draw: d})
						model[k] = d
					default:
						d = incrementalBlob(float64(rng.Intn(w+80)-40)+.25, float64(rng.Intn(h+60)-30)+.0625, float64(rng.Intn(15)+4), float64(frame)*.13, uint32(rng.Intn(1<<24)), uint8(rng.Intn(256)), j%2 == 0)
						edits = append(edits, GeometryEdit{k, GeometryUpsert, d})
						model[k] = d
					}
				}
				if frame%23 == 0 {
					bg = uint32(rng.Intn(1 << 24))
				}
				dmg, e := c.Apply(edits, bg, mode)
				if e != nil {
					t.Fatal(e)
				}
				incrementalReference(t, ref, model, bg)
				if !slices.Equal(c.Frame().Pixels, ref.Pixels) {
					for i, p := range ref.Pixels {
						if c.Frame().Pixels[i] != p {
							t.Fatalf("frame=%d mode=%s workers=%d pixel=%d,%d got=%x want=%x", frame, mode, workers, i%w, i/w, c.Frame().Pixels[i], p)
						}
					}
				}
				covered := make([]bool, w*h)
				for _, b := range dmg.Tiles {
					if !b.In(image.Rect(0, 0, w, h)) {
						t.Fatal("outside damage")
					}
					for y := b.Min.Y; y < b.Max.Y; y++ {
						for x := b.Min.X; x < b.Max.X; x++ {
							i := y*w + x
							if covered[i] {
								t.Fatal("overlapping tiles")
							}
							covered[i] = true
						}
					}
				}
				count := 0
				for i, p := range c.Frame().Pixels {
					if covered[i] {
						count++
					} else if p != old[i] {
						t.Fatal("missed damage")
					}
				}
				if count != dmg.RepaintedPixels {
					t.Fatal("damage count")
				}
			}
			// Invalid and duplicate edits must leave the complete frame and index untouched.
			old := slices.Clone(c.Frame().Pixels)
			for _, invalid := range [][]GeometryEdit{
				{{Key: 1000, Kind: GeometryRemove}},
				{{Key: 1000, Kind: GeometryUpsert}, {Key: 1000, Kind: GeometryUpsert}},
				{{Key: 1000, Kind: GeometryUpsert, Draw: CurveDraw{Commands: []CurveCommand{{Verb: CurveMove, A: Point{math.NaN(), 0}}}}}},
				{{Key: 1000, Kind: GeometryUpsert, Draw: CurveDraw{Rule: FillRule(9)}}},
			} {
				if _, err := c.Apply(invalid, 0xff, mode); err == nil {
					t.Fatal("accepted invalid batch")
				}
				if !slices.Equal(old, c.Frame().Pixels) {
					t.Fatal("invalid batch mutated frame")
				}
			}
			if d, e := c.Apply(nil, bg, mode); e != nil || d.Compiled != 0 || d.RepaintedPixels != 0 {
				t.Fatal("idle repaint")
			}
			// Remove all in arbitrary order; no stale pixels or tile memberships.
			var remove []GeometryEdit
			for k := range model {
				remove = append(remove, GeometryEdit{Key: k, Kind: GeometryRemove})
			}
			if d, e := c.Apply(remove, bg, mode); e != nil || d.Compiled != 0 {
				t.Fatal("removal compiled", d, e)
			}
			ref.Clear(bg)
			if !slices.Equal(ref.Pixels, c.Frame().Pixels) {
				t.Fatal("removal stale pixels")
			}
			for i := range c.tiles {
				if len(c.tiles[i].curves) != 0 {
					t.Fatal("stale spatial index")
				}
			}
			c.Close()
			c.Close()
			if _, e := c.Apply(nil, bg, mode); e == nil {
				t.Fatal("closed composer reused")
			}
		}
	}
}

func TestIncrementalPaintOnly(t *testing.T) {
	c, _ := NewIncrementalGeometry(64, 64, 16, 2, 0x101827)
	defer c.Close()
	d := incrementalBlob(16, 16, 9, 0, 0xffffff, 0, true)
	if _, e := c.Apply([]GeometryEdit{{Key: 1, Kind: GeometryUpsert, Draw: d}}, 0x101827, Scalar); e != nil {
		t.Fatal(e)
	}
	d.Color = 0xfa8652
	d.Opacity = 179
	damage, e := c.Apply([]GeometryEdit{{Key: 1, Kind: GeometryRestyle, Draw: d}}, 0x101827, Scalar)
	if e != nil || damage.Compiled != 0 || damage.RepaintedPixels == 0 {
		t.Fatal(damage, e)
	}
	ref := New(64, 64)
	incrementalReference(t, ref, map[uint64]CurveDraw{1: d}, 0x101827)
	if !slices.Equal(ref.Pixels, c.Frame().Pixels) {
		t.Fatal("transparent mask reused incorrectly")
	}
	if dmg, e := c.Apply([]GeometryEdit{{Key: 1, Kind: GeometryRestyle, Draw: d}}, 0x101827, Scalar); e != nil || len(dmg.Tiles) != 0 {
		t.Fatal("no-op paint caused damage")
	}
}

func TestIncrementalGeometryBench(t *testing.T) {
	if os.Getenv("VOA_INCREMENTAL_BENCH") == "" {
		t.Skip("VOA_INCREMENTAL_BENCH=1")
	}
	w, h := 1920, 1080
	n := 10000
	count := 35
	if s := os.Getenv("VOA_INCREMENTAL_WIDTH"); s != "" {
		w, _ = strconv.Atoi(s)
		h = w * 9 / 16
	}
	if s := os.Getenv("VOA_INCREMENTAL_PATHS"); s != "" {
		n, _ = strconv.Atoi(s)
	}
	if s := os.Getenv("VOA_INCREMENTAL_FRAMES"); s != "" {
		count, _ = strconv.Atoi(s)
	}
	workers := 4
	tile := 64
	if s := os.Getenv("VOA_INCREMENTAL_TILE"); s != "" {
		tile, _ = strconv.Atoi(s)
	}
	mode := AvailableSIMD()[len(AvailableSIMD())-1]
	if s := os.Getenv("VOA_INCREMENTAL_MODE"); s != "" {
		found := false
		for _, m := range AvailableSIMD() {
			if m.String() == s {
				mode = m
				found = true
			}
		}
		if !found {
			t.Fatalf("requested SIMD unavailable: %s", s)
		}
	}
	init := make([]CurveDraw, n)
	edits := make([]GeometryEdit, n)
	color := []uint32{0x9be7ff, 0xac94ff, 0xffb36a, 0x59ddc9}
	cols := int(math.Sqrt(float64(n)*float64(w)/float64(h))) + 1
	rows := (n + cols - 1) / cols
	makeDraw := func(i, frame int) CurveDraw {
		x := (float64(i%cols) + .5) * float64(w) / float64(cols)
		y := (float64(i/cols) + .5) * float64(h) / float64(rows)
		return incrementalBlob(x, y, 7+float64(i%4), float64(frame)*.17+float64(i)*.033, color[i%len(color)], uint8(130+i%126), i%3 == 0)
	}
	for i := range init {
		init[i] = makeDraw(i, 0)
		edits[i] = GeometryEdit{uint64(i), GeometryUpsert, init[i]}
	}
	changeCounts := []int{10, 100, 1000, 10000}
	if s := os.Getenv("VOA_INCREMENTAL_CHANGES"); s != "" {
		v, e := strconv.Atoi(s)
		if e != nil || v < 1 {
			t.Fatal("invalid changes")
		}
		changeCounts = []int{v}
	}
	for _, changes := range changeCounts {
		if changes > n {
			continue
		}
		full, e := NewDynamicComposer(w, h, 64, workers, DynamicStaged, CoverageSIMDBuckets)
		if e != nil {
			t.Fatal(e)
		}
		inc, e := NewIncrementalGeometry(w, h, tile, workers, dynamicBg)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = inc.Apply(edits, dynamicBg, mode); e != nil {
			t.Fatal(e)
		}
		ref := New(w, h)
		ops := slices.Clone(init)
		if e = full.RenderCurves(ref, ops, dynamicBg, mode); e != nil {
			t.Fatal(e)
		}
		if !slices.Equal(inc.Frame().Pixels, ref.Pixels) {
			t.Fatal("initial frame mismatch")
		}
		var a, b []time.Duration
		totalPixels, totalReplay := int64(0), int64(0)
		for frame := range count + 5 {
			// Rotation over all keys, each changed shape regenerates independent
			// control points. Dispersed updates exercise widespread damage.
			for j := range changes {
				i := (frame*137 + j*7919) % n
				op := makeDraw(i, frame+1)
				ops[i] = op
				edits[j] = GeometryEdit{uint64(i), GeometryUpsert, op}
			}
			var da, db time.Duration
			var dmg GeometryDamage
			runFull := func() {
				start := time.Now()
				if e := full.RenderCurves(ref, ops, dynamicBg, mode); e != nil {
					t.Fatal(e)
				}
				da = time.Since(start)
			}
			runInc := func() {
				start := time.Now()
				var err error
				dmg, err = inc.Apply(edits[:changes], dynamicBg, mode)
				db = time.Since(start)
				if err != nil {
					t.Fatal(err)
				}
			}
			if frame%2 == 0 {
				runFull()
				runInc()
			} else {
				runInc()
				runFull()
			}
			if dmg.Compiled != changes || !slices.Equal(inc.Frame().Pixels, ref.Pixels) {
				t.Fatalf("frame %d changed=%d mismatch or wrong compile count", frame, changes)
			}
			if frame >= 5 {
				a = append(a, da)
				b = append(b, db)
				totalPixels += int64(dmg.RepaintedPixels)
				totalReplay += int64(dmg.ReplayedShapes)
			}
		}
		sort.Slice(a, func(i, j int) bool { return a[i] < a[j] })
		sort.Slice(b, func(i, j int) bool { return b[i] < b[j] })
		t.Logf("%dx%d total=%d changed=%d tile=%d mode=%s full=%s incremental=%s pixels/frame=%.0f (%.1f%%) replay/frame=%.0f", w, h, n, changes, tile, mode, vStats(a), vStats(b), float64(totalPixels)/float64(count), 100*float64(totalPixels)/float64(count*w*h), float64(totalReplay)/float64(count))
		if dir := os.Getenv("VOA_INCREMENTAL_DIR"); dir != "" && changes == 100 {
			os.MkdirAll(dir, 0755)
			saveVector(t, filepath.Join(dir, "incremental-1080p.png"), inc.Frame())
		}
		inc.Close()
		full.Close()
		// Restore initial batch for the next workload.
		for i := range init {
			edits[i] = GeometryEdit{uint64(i), GeometryUpsert, init[i]}
		}
	}
}

// This opt-in tuning experiment interleaves all tile sizes and the full
// renderer on identical changing inputs, controlling for shared-host noise.
func TestIncrementalTileCompare(t *testing.T) {
	if os.Getenv("VOA_INCREMENTAL_TUNE") == "" {
		t.Skip("VOA_INCREMENTAL_TUNE=1")
	}
	const w, h, n = 1920, 1080, 10000
	mode := AvailableSIMD()[len(AvailableSIMD())-1]
	for _, m := range AvailableSIMD() {
		if m == AVX2 {
			mode = m
		}
	}
	const frames = 35
	colors := []uint32{0x9be7ff, 0xac94ff, 0xffb36a, 0x59ddc9}
	makeDraw := func(i, frame int) CurveDraw {
		x := (float64(i%134) + .5) * float64(w) / 134
		y := (float64(i/134) + .5) * float64(h) / 75
		return incrementalBlob(x, y, 7+float64(i%4), float64(frame)*.17+float64(i)*.033, colors[i%4], uint8(130+i%126), i%3 == 0)
	}
	type variant struct {
		tile   int
		c      *IncrementalGeometry
		times  []time.Duration
		pixels int64
		replay int64
	}
	rng := rand.New(rand.NewSource(4242))
	for _, changes := range []int{10, 100, 1000, 10000} {
		ops := make([]CurveDraw, n)
		edits := make([]GeometryEdit, n)
		for i := range ops {
			ops[i] = makeDraw(i, 0)
			edits[i] = GeometryEdit{uint64(i), GeometryUpsert, ops[i]}
		}
		var variants []variant
		for _, size := range []int{16, 32, 64} {
			c, e := NewIncrementalGeometry(w, h, size, 4, dynamicBg)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = c.Apply(edits, dynamicBg, mode); e != nil {
				t.Fatal(e)
			}
			variants = append(variants, variant{tile: size, c: c})
		}
		full, e := NewDynamicComposer(w, h, 64, 4, DynamicStaged, CoverageSIMDBuckets)
		if e != nil {
			t.Fatal(e)
		}
		ref := New(w, h)
		var fullTimes []time.Duration
		order := []int{0, 1, 2, 3}
		for frame := range frames + 5 {
			for j := range changes {
				i := (frame*137 + j*7919) % n
				ops[i] = makeDraw(i, frame+1)
				edits[j] = GeometryEdit{uint64(i), GeometryUpsert, ops[i]}
			}
			rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
			for _, i := range order {
				start := time.Now()
				if i == 0 {
					if e = full.RenderCurves(ref, ops, dynamicBg, mode); e != nil {
						t.Fatal(e)
					}
					if frame >= 5 {
						fullTimes = append(fullTimes, time.Since(start))
					}
				} else {
					v := &variants[i-1]
					d, err := v.c.Apply(edits[:changes], dynamicBg, mode)
					elapsed := time.Since(start)
					if err != nil || d.Compiled != changes {
						t.Fatal(d.Compiled, err)
					}
					if frame >= 5 {
						v.times = append(v.times, elapsed)
						v.pixels += int64(d.RepaintedPixels)
						v.replay += int64(d.ReplayedShapes)
					}
				}
			}
			for _, v := range variants {
				if !slices.Equal(v.c.Frame().Pixels, ref.Pixels) {
					t.Fatalf("tile %d frame %d differs", v.tile, frame)
				}
			}
		}
		t.Logf("%d/%d geometry changes full=%s (%s, %d interleaved frames)", changes, n, vStats(fullTimes), mode, frames)
		for _, v := range variants {
			t.Logf("tile=%d incremental=%s damage=%.2f%% replay=%.0f shapes/frame", v.tile, vStats(v.times), 100*float64(v.pixels)/float64(frames*w*h), float64(v.replay)/frames)
			v.c.Close()
		}
		full.Close()
	}
}

func TestIncrementalBulkThenSparse(t *testing.T) {
	const w, h, n = 241, 153, 400
	c, e := NewIncrementalGeometry(w, h, 16, 4, dynamicBg)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	ref := New(w, h)
	model := map[uint64]CurveDraw{}
	for frame := range 7 {
		var edits []GeometryEdit
		for j := range n {
			key := uint64(j)
			if frame == 0 || frame == 1 || (frame == 2 && j%2 == 0) {
				if frame == 2 {
					delete(model, key)
					edits = append(edits, GeometryEdit{Key: key, Kind: GeometryRemove})
				} else {
					d := incrementalBlob(float64(j%20)*12+.23, float64(j/20)*7.5+.41, 7, float64(frame), 0x75aae1, uint8(j%256), j%3 == 0)
					model[key] = d
					edits = append(edits, GeometryEdit{Key: key, Draw: d, Kind: GeometryUpsert})
				}
			} else if j == 11 || j == 15 {
				d := model[key]
				d.Opacity = uint8(frame * 40)
				model[key] = d
				edits = append(edits, GeometryEdit{Key: key, Kind: GeometryRestyle, Draw: d})
			}
		}
		if _, e := c.Apply(edits, dynamicBg, Scalar); e != nil {
			t.Fatal(e)
		}
		incrementalReference(t, ref, model, dynamicBg)
		if !slices.Equal(ref.Pixels, c.Frame().Pixels) {
			t.Fatal("bulk-to-sparse pixel mismatch", frame)
		}
		for _, tile := range c.tiles {
			for j, s := range tile.curves {
				if c.shapes[s.key] != s || !s.mask.Bounds.Overlaps(tile.clip) || (j > 0 && tile.curves[j-1].key >= s.key) {
					t.Fatal("bulk spatial index mismatch", frame)
				}
			}
		}
	}
}

func TestIncrementalBulkClusterDamage(t *testing.T) {
	const w, h, n = 256, 256, 400
	c, e := NewIncrementalGeometry(w, h, 16, 2, dynamicBg)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	model := map[uint64]CurveDraw{}
	edits := make([]GeometryEdit, n)
	for j := range n {
		x := float64(j%20)*3 + 8
		y := float64(j%10)*4 + 8
		if j >= n/2 {
			x += 160
			y += 160
		}
		d := incrementalBlob(x, y, 5, 0, 0xb1a1ff, 155, j%2 == 0)
		key := uint64(j)
		model[key] = d
		edits[j] = GeometryEdit{Key: key, Draw: d}
	}
	if _, e = c.Apply(edits, dynamicBg, Scalar); e != nil {
		t.Fatal(e)
	}
	for j := range n / 2 {
		d := incrementalBlob(float64(j%20)*3+8, float64(j%10)*4+8, 5, 1.4, 0xf8ad3d, 203, j%2 == 0)
		key := uint64(j)
		model[key] = d
		edits[j] = GeometryEdit{Key: key, Draw: d}
	}
	dmg, e := c.Apply(edits[:n/2], dynamicBg, Scalar)
	if e != nil {
		t.Fatal(e)
	}
	if dmg.RepaintedPixels > w*h/4 || dmg.Compiled != n/2 {
		t.Fatal("clustered bulk edits forced full repaint", dmg)
	}
	ref := New(w, h)
	incrementalReference(t, ref, model, dynamicBg)
	if !slices.Equal(ref.Pixels, c.Frame().Pixels) {
		t.Fatal("bulk clustered pixel mismatch")
	}
}
