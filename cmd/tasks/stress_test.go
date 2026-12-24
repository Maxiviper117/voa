package main

import (
	"bytes"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"

	engine "github.com/Maxiviper117/voa/internal/render"
	transport "github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/ui"
)

func TestPackedIndex(t *testing.T) {
	const n = 100000
	flat := buildFlat(n)
	packed := buildPacked(n, func(i int) stressRecord { return flat[i] })
	old := packed
	rng := rand.New(rand.NewSource(1016))
	for i := range 1000 {
		if i%3 == 0 {
			id := rng.Intn(n)
			r := flat[id]
			r.height = uint16(24 + rng.Intn(125))
			r.done = !r.done
			r.title += "λ"
			flat[id] = r
			packed = packed.set(id, r)
		}
		if flat.total() != packed.total() {
			t.Fatal("prefix total")
		}
		offset := uint64(rng.Int63n(int64(packed.total())))
		if a, b := flat.window(offset, stressHeight), packed.window(offset, stressHeight); !reflect.DeepEqual(a, b) {
			t.Fatalf("window mismatch %d", offset)
		}
		id := rng.Intn(n)
		idx, top := packed.at(packed.offset(id))
		if idx != id || top != packed.offset(id) {
			t.Fatal("inverse prefix")
		}
	}
	for _, id := range []int{0, 32, 64, 1024, 99999} {
		if old.get(id) != makeStressRecord(id) {
			t.Fatal("persistent page mutated")
		}
	}
	t.Log("1,000 exact randomized variable-height windows, 334 height/title/status changes, inverse prefix lookup")
}
func stressActions() []stressAction {
	return []stressAction{
		{"edit", 1}, {"hover", 1}, {"scroll", 8}, {"scroll", 33}, {"edit", -1}, {"scroll", -21}, {"hover", 0},
		{"scroll", 96}, {"scroll", -47}, {"jump", 1234567}, {"edit", 1}, {"scroll", 17}, {"edit", -1}, {"hover", 1},
		{"scroll", 15}, {"scroll", -35}, {"jump", 32000000}, {"edit", 1}, {"edit", -1}, {"scroll", 7},
	}
}
func TestCombinedStressNative(t *testing.T) {
	if os.Getenv("VOA_STRESS_NATIVE") == "" {
		t.Skip("VOA_STRESS_NATIVE=1")
	}
	n := 1000000
	if v := os.Getenv("VOA_STRESS_ROWS"); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil || parsed < 1000000 {
			t.Fatal(v)
		}
		n = parsed
	}
	start := uint64(12345600)
	base := newFlatStress(n, start)
	opt := newPackedStress(n, start)
	actions := stressActions()
	if v := os.Getenv("VOA_STRESS_CHECK_COUNT"); v != "" {
		count, err := strconv.Atoi(v)
		if err != nil || count < 0 {
			t.Fatal(v)
		}
		rng := rand.New(rand.NewSource(2116))
		for i := range count {
			switch i % 7 {
			case 0:
				actions = append(actions, stressAction{"jump", rng.Intn(n*64 - 10000)})
			case 1:
				actions = append(actions, stressAction{"edit", 1})
			case 2:
				actions = append(actions, stressAction{"hover", 1})
			case 3:
				actions = append(actions, stressAction{"scroll", rng.Intn(85) - 42})
			case 4:
				actions = append(actions, stressAction{"scroll", rng.Intn(85) - 42})
			case 5:
				actions = append(actions, stressAction{"edit", -1})
			case 6:
				actions = append(actions, stressAction{"hover", 0})
			}
		}
	}
	dir := os.Getenv("VOA_STRESS_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	if e := os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	for _, mode := range []string{"full", "damage"} {
		w, a, e := ui.OpenRenderer("Combined stress", stressWidth, stressHeight, ui.Auto)
		if e != nil {
			t.Fatal(e)
		}
		r := engine.NewRenderer(w, a)
		if mode == "damage" {
			a.EnableExperimentalFixedPatch()
			if e = a.EnableExperimentalDamage(); e != nil {
				t.Fatal(e)
			}
			e = r.Apply(opt.snap.thaw())
		} else {
			e = r.Apply(base.view())
		}
		if e != nil {
			t.Fatal(e)
		}
		if _, e = r.Present(filepath.Join(dir, mode+"-00.png")); e != nil {
			t.Fatal(e)
		}
		for i, action := range actions {
			if mode == "full" {
				base.apply(action)
				e = r.Apply(base.view())
			} else {
				_, _, e = applyStressNative(r, opt, action, true)
			}
			if e != nil {
				t.Fatalf("%d %s: %v", i, mode, e)
			}
			if _, e = r.Present(filepath.Join(dir, fmt.Sprintf("%s-%02d.png", mode, i+1))); e != nil {
				t.Fatal(e)
			}
		}
		t.Logf("%s %+v", mode, a.ExperimentalDamageMetrics())
		a.Close()
		w.Close()
	}
	for i := 0; i <= len(actions); i++ {
		a := pngBytes(t, filepath.Join(dir, fmt.Sprintf("full-%02d.png", i)))
		b := pngBytes(t, filepath.Join(dir, fmt.Sprintf("damage-%02d.png", i)))
		if !bytes.Equal(a, b) {
			count := 0
			minX, minY, maxX, maxY := stressWidth, stressHeight, 0, 0
			for j := 0; j < len(a); j += 4 {
				if !bytes.Equal(a[j:j+4], b[j:j+4]) {
					count++
					x, y := (j/4)%stressWidth, (j/4)/stressWidth
					minX = min(minX, x)
					minY = min(minY, y)
					maxX = max(maxX, x)
					maxY = max(maxY, y)
				}
			}
			t.Fatalf("frame %d %d differing pixels bounds %d,%d-%d,%d", i, count, minX, minY, maxX, maxY)
		}
	}
	baseEnd, optEnd := base.view(), opt.snap.thaw()
	baseEnd.Revision = optEnd.Revision
	if !equalStressScenes(baseEnd, optEnd) {
		t.Fatal("final scene divergence")
	}
	t.Logf("%d full native frames matched at %d logical rows", len(actions)+1, n)
}
func BenchmarkPackedWindows(b *testing.B) {
	for _, n := range []int{1000000, 10000000} {
		b.Run(fmt.Sprintf("flat_%d", n), func(b *testing.B) {
			rows := buildFlat(n)
			total := rows.total()
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				offset := uint64(i+1) * 11400714819323198485 % (total - stressHeight)
				v := rows.window(offset, stressHeight)
				if len(v) == 0 {
					b.Fatal("empty")
				}
			}
		})
		b.Run(fmt.Sprintf("packed_%d", n), func(b *testing.B) {
			rows := buildPacked(n, makeStressRecord)
			total := rows.total()
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				offset := uint64(i+1) * 11400714819323198485 % (total - stressHeight)
				v := rows.window(offset, stressHeight)
				if len(v) == 0 {
					b.Fatal("empty")
				}
			}
		})
	}
}
func TestStressTenMillion(t *testing.T) {
	if os.Getenv("VOA_STRESS_BIG") == "" {
		t.Skip("VOA_STRESS_BIG=1")
	}
	const n = 10000000
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	rows := buildPacked(n, makeStressRecord)
	build := time.Since(start)
	runtime.GC()
	runtime.ReadMemStats(&after)
	retained := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	old := rows
	rng := rand.New(rand.NewSource(1016))
	var times []time.Duration
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := range 10000 {
		// Heavy random seek + variable-height record edit + window query. The
		// persistent old snapshot must remain untouched for every edit.
		id := rng.Intn(n)
		y := uint64(rng.Int63n(int64(rows.total())))
		start := time.Now()
		r := rows.get(id)
		r.height = uint16(40 + (i % 80))
		r.done = !r.done
		r.title = "Dirty record"
		rows = rows.set(id, r)
		v := rows.window(y, stressHeight)
		if len(v) == 0 {
			t.Fatal("window empty")
		}
		if rows.get(id) != r || old.get(id) != makeStressRecord(id) {
			t.Fatal("page corruption")
		}
		times = append(times, time.Since(start))
	}
	runtime.ReadMemStats(&after)
	slices.Sort(times)
	t.Logf("%d records; cold build=%v live heap=%d bytes; 10,000 random height/style/text edits + indexed seeks p50=%v p95=%v p99=%v bytes/op=%d allocs/op=%d", n, build, retained, times[4999], times[9499], times[9899], (after.TotalAlloc-before.TotalAlloc)/10000, (after.Mallocs-before.Mallocs)/10000)
	runtime.KeepAlive(rows)
	runtime.KeepAlive(old)
}
func TestStressNativeBench(t *testing.T) {
	if os.Getenv("VOA_STRESS_BENCH") == "" {
		t.Skip("VOA_STRESS_BENCH=1")
	}
	n := 1000000
	if v := os.Getenv("VOA_STRESS_ROWS"); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil || parsed < 1000000 {
			t.Fatal(v)
		}
		n = parsed
	}
	measureCount := 200
	if v := os.Getenv("VOA_STRESS_MEASURE"); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil || parsed < 20 {
			t.Fatal(v)
		}
		measureCount = parsed
	}
	// Three modes: current flat scan+full mailbox+full draw, packed/indexed
	// and typed incremental editor but full draw, then all optimizations.
	for _, mode := range []string{"full", "incremental", "damage"} {
		t.Run(mode, func(t *testing.T) {
			const start = 12345600
			var base *flatStressRuntime
			var opt *packedStressRuntime
			w, a, e := ui.OpenRenderer("Stress benchmark", stressWidth, stressHeight, ui.Auto)
			if e != nil {
				t.Fatal(e)
			}
			defer w.Close()
			defer a.Close()
			r := engine.NewRenderer(w, a)
			var mailbox transport.Mailbox
			if mode == "full" {
				base = newFlatStress(n, start)
				e = r.Apply(base.view())
			} else {
				opt = newPackedStress(n, start)
				a.EnableExperimentalFixedPatch()
				if mode == "damage" {
					if e = a.EnableExperimentalDamage(); e != nil {
						t.Fatal(e)
					}
				}
				e = r.Apply(opt.snap.thaw())
			}
			if e != nil {
				t.Fatal(e)
			}
			if _, e = r.Present(""); e != nil {
				t.Fatal(e)
			}
			actions := stressActions()
			var total, edit, scroll, jump []time.Duration
			var before, after runtime.MemStats
			for i := range measureCount + 20 {
				if i == 20 {
					runtime.GC()
					runtime.ReadMemStats(&before)
				}
				action := actions[i%len(actions)]
				// Vary jump destinations across the million-record dataset.
				if action.kind == "jump" {
					action.amount = (action.amount + i*928331) % (n*64 - 2000)
				}
				start := time.Now()
				if mode == "full" {
					base.apply(action)
					s := base.view()
					if e = mailbox.Publish(s); e != nil {
						t.Fatal(e)
					}
					s, _, e = mailbox.After(0)
					if e == nil {
						e = r.Apply(s)
					}
				} else {
					_, _, e = applyStressNative(r, opt, action, mode == "damage")
				}
				if e != nil {
					t.Fatal(i, action, e)
				}
				if _, e = r.Present(""); e != nil {
					t.Fatal(e)
				}
				if i >= 20 {
					d := time.Since(start)
					total = append(total, d)
					switch action.kind {
					case "edit", "hover":
						edit = append(edit, d)
					case "scroll":
						scroll = append(scroll, d)
					case "jump":
						jump = append(jump, d)
					}
				}
			}
			runtime.ReadMemStats(&after)
			percentiles := func(a []time.Duration) string {
				slices.Sort(a)
				return fmt.Sprintf("%v/%v", a[(len(a)-1)/2], a[(len(a)-1)*95/100])
			}
			t.Logf("p50/p95 total=%s edit+hover=%s scroll=%s jump=%s bytes/op=%d allocs/op=%d damage=%+v", percentiles(total), percentiles(edit), percentiles(scroll), percentiles(jump), (after.TotalAlloc-before.TotalAlloc)/uint64(measureCount), (after.Mallocs-before.Mallocs)/uint64(measureCount), a.ExperimentalDamageMetrics())
		})
	}
}

func TestStressIndexedBench(t *testing.T) {
	if os.Getenv("VOA_STRESS_BIG") == "" {
		t.Skip("VOA_STRESS_BIG=1")
	}
	for _, n := range []int{1000000, 10000000} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			flat := buildFlat(n)
			packed := buildPacked(n, func(i int) stressRecord { return flat[i] })
			if total := flat.total(); total != packed.total() {
				t.Fatal(total, packed.total())
			}
			rng := rand.New(rand.NewSource(1016))
			var flatTimes, idxTimes []time.Duration
			for range 100 {
				y := uint64(rng.Int63n(int64(packed.total() - stressHeight)))
				start := time.Now()
				a := flat.window(y, stressHeight)
				flatTimes = append(flatTimes, time.Since(start))
				start = time.Now()
				b := packed.window(y, stressHeight)
				idxTimes = append(idxTimes, time.Since(start))
				if !reflect.DeepEqual(a, b) {
					t.Fatal("window differs", y)
				}
			}
			stats := func(a []time.Duration) string { slices.Sort(a); return fmt.Sprintf("%v/%v", a[49], a[94]) }
			t.Logf("100 identical random variable-height windows, p50/p95 flat=%s indexed=%s", stats(flatTimes), stats(idxTimes))
		})
	}
}

func TestPackedMemory(t *testing.T) {
	mode := os.Getenv("VOA_PACKED_HEAP")
	if mode == "" {
		t.Skip("VOA_PACKED_HEAP=flat, vector, or packed")
	}
	const n = 1000000
	runtime.GC()
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	switch mode {
	case "flat":
		rows := buildFlat(n)
		elapsed := time.Since(start)
		runtime.GC()
		runtime.GC()
		runtime.ReadMemStats(&after)
		runtime.KeepAlive(rows)
		t.Logf("%d variable-height records, %s, heap delta=%d bytes build=%v", n, mode, int64(after.HeapAlloc)-int64(before.HeapAlloc), elapsed)
	case "vector":
		rows := makeExpVec(buildFlat(n))
		elapsed := time.Since(start)
		runtime.GC()
		runtime.GC()
		runtime.ReadMemStats(&after)
		runtime.KeepAlive(rows)
		t.Logf("%d variable-height records, %s, heap delta=%d bytes build=%v", n, mode, int64(after.HeapAlloc)-int64(before.HeapAlloc), elapsed)
	case "packed":
		rows := buildPacked(n, makeStressRecord)
		elapsed := time.Since(start)
		runtime.GC()
		runtime.GC()
		runtime.ReadMemStats(&after)
		runtime.KeepAlive(rows)
		t.Logf("%d variable-height records, %s, heap delta=%d bytes build=%v", n, mode, int64(after.HeapAlloc)-int64(before.HeapAlloc), elapsed)
	default:
		t.Fatal(mode)
	}
}
