package main

import (
	"fmt"
	"image"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/ui"
)

type ownRow struct {
	normalized scene.SnapshotNode
	surface    *ownraster.Surface
	y          int
}
type ownJob struct {
	layer    *ownRow
	commands []ownraster.Command
	template *ownraster.Surface
}
type ownTemplateKey struct {
	W, H, N  int
	Commands [8]ownraster.Command
}
type ownRetained struct {
	templates                map[ownTemplateKey]*ownraster.Surface
	useTemplates             bool
	templateHits             int
	painter                  *platform.OwnPainter
	frame, display           *ownraster.Surface
	rows                     map[string]*ownRow
	spare                    []*ownraster.Surface
	jobs                     []ownJob
	composite                []*ownRow
	damage                   []image.Rectangle
	workers                  int
	rasterized, copied, hits int
}

func newOwnRetained(p *platform.OwnPainter, w, h, workers int) *ownRetained {
	return &ownRetained{painter: p, frame: ownraster.New(w, h), display: ownraster.New(w, h), rows: map[string]*ownRow{}, workers: workers, templates: map[ownTemplateKey]*ownraster.Surface{}, useTemplates: os.Getenv("VOA_OWN_TEMPLATE") != "0"}
}
func sameOwnNode(a, b scene.SnapshotNode) bool {
	if a.Key != b.Key || a.Label != b.Label || a.Kind != b.Kind || a.Class != b.Class || a.Style != b.Style || a.Caret != b.Caret || a.Binding != b.Binding || len(a.Children) != len(b.Children) {
		return false
	}
	if (a.Absolute == nil) != (b.Absolute == nil) || (a.Absolute != nil && *a.Absolute != *b.Absolute) {
		return false
	}
	for i := range a.Children {
		if !sameOwnNode(a.Children[i], b.Children[i]) {
			return false
		}
	}
	return true
}
func (r *ownRetained) draw(s scene.Scene) error {
	// Row layers are valid only for the continuous, opaque, full-width viewport
	// fixture. Reject unsupported composition instead of silently dropping pixels.
	if s.Width != r.frame.W || s.Height != r.frame.H || s.Root.Style.BG == 0 {
		return fmt.Errorf("unsupported viewport")
	}
	keep := make(map[string]bool, len(s.Root.Children))
	for _, row := range s.Root.Children {
		keep[row.Key] = true
	}
	for k, old := range r.rows {
		if !keep[k] {
			r.spare = append(r.spare, old.surface)
			delete(r.rows, k)
		}
	}
	r.jobs = r.jobs[:0]
	r.composite = r.composite[:0]
	r.damage = r.damage[:0]
	edge := 0
	for _, row := range s.Root.Children {
		b := row.Absolute
		if b == nil || b.X != 0 || b.W != float64(s.Width) || b.Y != float64(int(b.Y)) || b.H != float64(int(b.H)) || b.H <= 0 || row.Style.BG == 0 || row.Style.Radius != 0 || row.Style.Border || row.Style.RingWidth != 0 {
			return fmt.Errorf("layer not opaque integer row")
		}
		y, h := int(b.Y), int(b.H)
		lo, hi := max(0, y), min(s.Height, y+h)
		if lo != edge || hi <= lo {
			return fmt.Errorf("viewport layer gap or overlap")
		}
		edge = hi
		normalized := row
		rect := *b
		rect.Y = 0
		normalized.Absolute = &rect
		old := r.rows[row.Key]
		if old != nil && sameOwnNode(old.normalized, normalized) {
			r.hits++
			if old.y != y {
				old.y = y
				r.composite = append(r.composite, old)
			}
			continue
		}
		if old == nil {
			var surface *ownraster.Surface
			if n := len(r.spare); n > 0 {
				surface = r.spare[n-1]
				r.spare = r.spare[:n-1]
			} else {
				surface = ownraster.New(s.Width, h)
			}
			old = &ownRow{surface: surface}
			r.rows[row.Key] = old
		}
		old.normalized, old.y = normalized, y
		old.surface.Reset(s.Width, h)
		tree, e := scene.MountScene(normalized, nil)
		if e != nil {
			return e
		}
		cmds, e := r.painter.Compile(tree.Root, rect)
		if e != nil {
			return e
		}
		var template *ownraster.Surface
		if r.useTemplates {
			key := ownTemplateKey{W: s.Width, H: h}
			for _, cmd := range cmds {
				if cmd.Mask != nil || cmd.Volatile || key.N == len(key.Commands) {
					break
				}
				key.Commands[key.N] = cmd
				key.N++
			}
			if key.N > 0 {
				template = r.templates[key]
				if template == nil {
					if len(r.templates) >= 32 {
						clear(r.templates)
					}
					template = ownraster.New(s.Width, h)
					template.Paint(cmds[:key.N], &r.painter.Corners)
					r.templates[key] = template
				} else {
					r.templateHits++
				}
				cmds = cmds[key.N:]
			}
		}
		r.jobs = append(r.jobs, ownJob{old, cmds, template})
		r.composite = append(r.composite, old)
	}
	if edge != s.Height {
		return fmt.Errorf("viewport not entirely covered")
	}
	// Workers own disjoint row buffers; font shaping and mask cache writes happen
	// before launching them. The only shared mutable structure is the corner cache.
	count := min(r.workers, len(r.jobs))
	draw := func(start, step int) {
		for i := start; i < len(r.jobs); i += step {
			j := r.jobs[i]
			if j.template != nil {
				copy(j.layer.surface.Pixels, j.template.Pixels)
			}
			j.layer.surface.Paint(j.commands, &r.painter.Corners)
		}
	}
	if count > 1 {
		var wg sync.WaitGroup
		for i := 1; i < count; i++ {
			wg.Add(1)
			go func(i int) { defer wg.Done(); draw(i, count) }(i)
		}
		draw(0, count)
		wg.Wait()
	} else if count == 1 {
		draw(0, 1)
	}
	for _, j := range r.jobs {
		r.rasterized += j.layer.surface.W * j.layer.surface.H
	}
	for _, j := range r.composite {
		r.frame.CopyRows(j.surface, j.y)
		r.damage = append(r.damage, image.Rect(0, max(0, j.y), s.Width, min(s.Height, j.y+j.surface.H)))
		r.copied += j.surface.W * max(0, min(s.Height, j.y+j.surface.H)-max(0, j.y))
	}
	return nil
}
func saveOwn(t *testing.T, path string, s *ownraster.Surface) {
	t.Helper()
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if e = png.Encode(f, s.Image()); e != nil {
		t.Fatal(e)
	}
}
func TestOwnRasterOracle(t *testing.T) {
	if os.Getenv("VOA_OWN_ORACLE") == "" {
		t.Skip("VOA_OWN_ORACLE=1")
	}
	w, a, e := ui.OpenRenderer("Voa own raster", stressWidth, stressHeight, ui.Auto)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	defer a.Close()
	p := platform.NewOwnPainter(a)
	direct, e := platform.OpenOwnWindowSurface(stressWidth, stressHeight)
	if e != nil {
		t.Fatal(e)
	}
	defer direct.Close()
	n, _ := strconv.Atoi(os.Getenv("VOA_STRESS_ROWS"))
	if n == 0 {
		n = 1000000
	}
	x := newPackedStress(n, 12345600)
	r := newOwnRetained(p, stressWidth, stressHeight, 4)
	full := ownraster.New(stressWidth, stressHeight)
	actions := stressActions()
	rng := rand.New(rand.NewSource(2016))
	for i := range 100 {
		switch i % 5 {
		case 0:
			actions = append(actions, stressAction{"jump", rng.Intn(n*64 - 10000)})
		case 1:
			actions = append(actions, stressAction{"scroll", rng.Intn(201) - 100})
		case 2:
			actions = append(actions, stressAction{"edit", 1})
		case 3:
			actions = append(actions, stressAction{"hover", rng.Intn(2)})
		case 4:
			actions = append(actions, stressAction{"edit", -1})
		}
	}
	dir := os.Getenv("VOA_OWN_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	if e = os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	for i := 0; i <= len(actions); i++ {
		if i > 0 {
			x.apply(actions[i-1])
		}
		s := x.snap.thaw()
		if e = r.draw(s); e != nil {
			t.Fatal(i, e)
		}
		tree, e := scene.MountScene(s.Root, nil)
		if e != nil {
			t.Fatal(e)
		}
		cmds, e := p.Compile(tree.Root, scene.Rect{W: stressWidth, H: stressHeight})
		if e != nil {
			t.Fatal(e)
		}
		full.Clear(0x020617)
		full.Paint(cmds, &p.Corners)
		if !slices.Equal(full.Pixels, r.frame.Pixels) {
			n := 0
			first := -1
			for k := range full.Pixels {
				if full.Pixels[k] != r.frame.Pixels[k] {
					n++
					if first < 0 {
						first = k
					}
				}
			}
			saveOwn(t, filepath.Join(dir, "mismatch-full.png"), full)
			saveOwn(t, filepath.Join(dir, "mismatch-retained.png"), r.frame)
			t.Fatalf("frame %d: %d mismatched pixels, first %d,%d", i, n, first%stressWidth, first/stressWidth)
		}
		if e = w.OwnPresent(r.frame); e != nil {
			t.Fatal(e)
		}
		if _, e = direct.Present(r.frame, r.damage); e != nil {
			t.Fatal(e)
		}
		if e = direct.Verify(r.frame); e != nil {
			t.Fatal(i, e)
		}
		if i == 0 || i == 1 || i == 10 || i == 17 || i == len(actions) {
			saveOwn(t, filepath.Join(dir, fmt.Sprintf("own-%03d.png", i)), r.frame)
		}
	}
	t.Logf("%d exact retained/full framebuffer comparisons; actual SDL texture and direct surface present passed, rasterized=%d copied=%d cache hits=%d", len(actions)+1, r.rasterized, r.copied, r.hits)
}
func TestOwnRasterBench(t *testing.T) {
	if os.Getenv("VOA_OWN_BENCH") == "" {
		t.Skip("VOA_OWN_BENCH=1")
	}
	n, _ := strconv.Atoi(os.Getenv("VOA_STRESS_ROWS"))
	if n == 0 {
		n = 1000000
	}
	count, _ := strconv.Atoi(os.Getenv("VOA_STRESS_MEASURE"))
	if count == 0 {
		count = 200
	}
	workers, _ := strconv.Atoi(os.Getenv("VOA_OWN_WORKERS"))
	if workers == 0 {
		workers = 2
	}
	native := os.Getenv("VOA_OWN_NATIVE") == "1"
	projected := os.Getenv("VOA_OWN_PROJECT") == "1"
	directMode := os.Getenv("VOA_OWN_NATIVE") == "2"
	w, a, e := ui.OpenRenderer("Own raster benchmark", stressWidth, stressHeight, ui.Auto)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	defer a.Close()
	p := platform.NewOwnPainter(a)
	var direct *platform.OwnWindowSurface
	if directMode {
		direct, e = platform.OpenOwnWindowSurface(stressWidth, stressHeight)
		if e != nil {
			t.Fatal(e)
		}
		defer direct.Close()
	}
	presentedBytes := 0
	startBuild := time.Now()
	var x *packedStressRuntime
	var projection *ownProjection
	var initial scene.Scene
	if projected {
		projection = newOwnProjection(n, 12345600)
		initial = projection.scene()
	} else {
		x = newPackedStress(n, 12345600)
		initial = x.snap.thaw()
	}
	r := newOwnRetained(p, stressWidth, stressHeight, workers)
	if e = r.draw(initial); e != nil {
		t.Fatal(e)
	}
	t.Logf("rows=%d workers=%d native=%v cold build=%v", n, workers, native, time.Since(startBuild))
	actions := stressActions()
	total, edit, scroll, jump := []time.Duration{}, []time.Duration{}, []time.Duration{}, []time.Duration{}
	pre, paint, present := []time.Duration{}, []time.Duration{}, []time.Duration{}
	var before, after runtime.MemStats
	for i := range count + 20 {
		if i == 20 {
			runtime.GC()
			runtime.ReadMemStats(&before)
		}
		action := actions[i%20]
		if action.kind == "jump" {
			action.amount = (action.amount + i*928331) % (n*64 - 2000)
		}
		start := time.Now()
		var s scene.Scene
		if projected {
			projection.step(action)
			s = projection.scene()
		} else {
			x.apply(action)
			s = x.snap.thaw()
		}
		p0 := time.Now()
		if e = r.draw(s); e != nil {
			t.Fatal(i, e)
		}
		p1 := time.Now()
		if directMode {
			var copied int
			copied, e = direct.Present(r.frame, r.damage)
			if e != nil {
				t.Fatal(e)
			}
			presentedBytes += copied
		} else if native {
			if e = w.OwnPresent(r.frame); e != nil {
				t.Fatal(e)
			}
		} else {
			copy(r.display.Pixels, r.frame.Pixels)
		}
		end := time.Now()
		if i < 20 {
			continue
		}
		d := end.Sub(start)
		total = append(total, d)
		pre = append(pre, p0.Sub(start))
		paint = append(paint, p1.Sub(p0))
		present = append(present, end.Sub(p1))
		switch action.kind {
		case "edit", "hover":
			edit = append(edit, d)
		case "scroll":
			scroll = append(scroll, d)
		case "jump":
			jump = append(jump, d)
		}
	}
	runtime.ReadMemStats(&after)
	stats := func(x []time.Duration) string {
		slices.Sort(x)
		return fmt.Sprintf("%v/%v", x[(len(x)-1)/2], x[(len(x)-1)*95/100])
	}
	t.Logf("p50/p95 total=%s edit+hover=%s scroll=%s jump=%s state=%s paint+composite=%s present=%s bytes/op=%d allocs/op=%d rasterized=%d copied=%d hits=%d", stats(total), stats(edit), stats(scroll), stats(jump), stats(pre), stats(paint), stats(present), (after.TotalAlloc-before.TotalAlloc)/uint64(count), (after.Mallocs-before.Mallocs)/uint64(count), r.rasterized, r.copied, r.hits)
	if directMode {
		if e = direct.Verify(r.frame); e != nil {
			t.Fatal(e)
		}
		t.Logf("direct surface transmitted bytes=%d; template hits=%d", presentedBytes, r.templateHits)
	}
	runtime.KeepAlive(x)
	runtime.KeepAlive(projection)
	runtime.KeepAlive(r)
}
