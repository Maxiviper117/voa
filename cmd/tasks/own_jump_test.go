package main

import (
	"fmt"
	"image"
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
	"github.com/Maxiviper117/voa/style"
	"github.com/Maxiviper117/voa/ui"
)

// These fixed-width leaf slots are eligible only if text does not participate in
// sizing. Every other layout must use the general scene renderer.
type fastTemplateKey struct {
	W, H  int
	Row   style.Style
	Kind  [3]string
	Slots [3]style.Style
}
type fastTemplate struct {
	root       *scene.Node
	background *ownraster.Surface
}
type fastRow struct {
	node scene.SnapshotNode
	y, h int
}
type fastJob struct {
	y, h     int
	template *fastTemplate
	commands []ownraster.Command
}
type fastRaster struct {
	painter                        *platform.OwnPainter
	templates                      map[fastTemplateKey]*fastTemplate
	previous, next                 map[string]fastRow
	jobs                           []fastJob
	dirty                          []image.Rectangle
	buffers                        [][]ownraster.Command
	workers                        int
	valid                          bool
	compiled, hits, moved, painted int
}

func newFastRaster(p *platform.OwnPainter, workers int) *fastRaster {
	return &fastRaster{painter: p, templates: map[fastTemplateKey]*fastTemplate{}, previous: map[string]fastRow{}, next: map[string]fastRow{}, workers: workers}
}
func makeFastKey(row scene.SnapshotNode, width int) (fastTemplateKey, error) {
	b := row.Absolute
	if b == nil || b.X != 0 || b.W != float64(width) || b.Y != float64(int(b.Y)) || b.H != float64(int(b.H)) || b.H <= 0 || row.Style.BG == 0 || row.Style.Radius != 0 || row.Style.Border || row.Style.RingWidth != 0 || row.Style.Stack || !row.Style.Row || len(row.Children) != 3 {
		return fastTemplateKey{}, fmt.Errorf("unsupported layer")
	}
	k := fastTemplateKey{W: width, H: int(b.H), Row: row.Style}
	for i, c := range row.Children {
		if c.Absolute != nil || len(c.Children) != 0 || (c.Kind != "text" && c.Kind != "input" && c.Kind != "button") || (c.Style.W <= 0 && !c.Style.Grow) {
			return k, fmt.Errorf("content-dependent slot")
		}
		k.Kind[i] = c.Kind
		k.Slots[i] = c.Style
	}
	return k, nil
}
func (r *fastRaster) template(k fastTemplateKey) (*fastTemplate, error) {
	if t := r.templates[k]; t != nil {
		r.hits++
		return t, nil
	}
	rect := scene.Rect{W: float64(k.W), H: float64(k.H)}
	root := &scene.Node{Kind: "box", Style: k.Row, Caret: -1, Absolute: &rect}
	for i, s := range k.Slots {
		root.Children = append(root.Children, &scene.Node{Kind: k.Kind[i], Style: s, Caret: -1})
	}
	root.Layout(rect)
	// A layer may not paint outside its row. This fixture rejects overflowing slots.
	for _, c := range root.Children {
		b := c.Bounds
		if b.X < 0 || b.Y < 0 || b.X+b.W > rect.W || b.Y+b.H > rect.H || c.Style.RingWidth != 0 {
			return nil, fmt.Errorf("slot outside row")
		}
	}
	cmds, e := r.painter.CompileLaidOut(root, nil)
	if e != nil {
		return nil, e
	}
	bg := ownraster.New(k.W, k.H)
	bg.Paint(cmds, &r.painter.Corners)
	t := &fastTemplate{root, bg}
	if len(r.templates) >= 64 {
		clear(r.templates)
	}
	r.templates[k] = t
	r.compiled++
	return t, nil
}
func (r *fastRaster) draw(frame *ownraster.Surface, s scene.Scene, force bool) ([]image.Rectangle, error) {
	if frame.W != s.Width || frame.H != s.Height {
		return nil, fmt.Errorf("frame size")
	}
	clear(r.next)
	r.jobs = r.jobs[:0]
	r.dirty = r.dirty[:0]
	edge := 0
	// Determine a global scroll translation from a stable overlapping row.
	shift := 0
	if r.valid && !force {
		for _, row := range s.Root.Children {
			if old, ok := r.previous[row.Key]; ok && row.Absolute != nil {
				shift = int(row.Absolute.Y) - old.y
				break
			}
		}
	}
	if shift <= -s.Height || shift >= s.Height {
		force = true
		shift = 0
	}
	if !r.valid {
		force = true
	}
	// Validate and compile first, before mutating the framebuffer.
	for _, row := range s.Root.Children {
		k, e := makeFastKey(row, s.Width)
		if e != nil {
			r.valid = false
			return nil, e
		}
		y, h := int(row.Absolute.Y), k.H
		lo, hi := max(0, y), min(s.Height, y+h)
		if lo != edge || hi <= lo {
			r.valid = false
			return nil, fmt.Errorf("incomplete viewport")
		}
		edge = hi
		normalized := row
		b := *row.Absolute
		b.Y = 0
		normalized.Absolute = &b
		r.next[row.Key] = fastRow{normalized, y, h}
		old, ok := r.previous[row.Key]
		// A shifted row is reusable only if every destination pixel maps to
		// pixels that actually existed in that row in the prior viewport.
		if !force && ok && old.y+shift == y && sameOwnNode(old.node, normalized) && lo-shift >= max(0, old.y) && hi-shift <= min(s.Height, old.y+old.h) {
			continue
		}
		t, e := r.template(k)
		if e != nil {
			r.valid = false
			return nil, e
		}
		for i, c := range row.Children {
			t.root.Children[i].Label = c.Label
			t.root.Children[i].Caret = c.Caret
		}
		i := len(r.jobs)
		if i >= len(r.buffers) {
			r.buffers = append(r.buffers, nil)
		}
		cmds, e := r.painter.CompileDynamic(t.root, r.buffers[i])
		if e != nil {
			r.valid = false
			return nil, e
		}
		r.buffers[i] = cmds
		// Shift only the clipped top-row commands into that subview's origin.
		if y < lo {
			delta := y - lo
			for i := range cmds {
				if cmds[i].Mask != nil {
					cmds[i].Y += delta
					cmds[i].Clip = cmds[i].Clip.Add(image.Pt(0, delta))
				} else {
					cmds[i].Box.Y += float64(delta)
				}
			}
		}
		r.jobs = append(r.jobs, fastJob{y, h, t, cmds})
		r.dirty = append(r.dirty, image.Rect(0, lo, s.Width, hi))
	}
	if edge != s.Height {
		r.valid = false
		return nil, fmt.Errorf("viewport not covered")
	}
	// Overlapping native pixel moves use memmove, not intermediate raster buffers.
	if !force && shift != 0 {
		lo, hi := max(0, shift), min(s.Height, s.Height+shift)
		copy(frame.Pixels[lo*s.Width:hi*s.Width], frame.Pixels[(lo-shift)*s.Width:(hi-shift)*s.Width])
		r.moved += (hi - lo) * s.Width
		r.dirty = append(r.dirty, image.Rect(0, lo, s.Width, hi))
	}
	// Compile results are immutable for the worker phase. Surface views are
	// disjoint because viewport ownership was validated before any writes.
	n := min(max(r.workers, 1), len(r.jobs))
	draw := func(start, step int) {
		for i := start; i < len(r.jobs); i += step {
			j := r.jobs[i]
			lo, hi := max(0, j.y), min(s.Height, j.y+j.h)
			target := ownraster.Surface{W: s.Width, H: hi - lo, Pixels: frame.Pixels[lo*s.Width : hi*s.Width]}
			tpl := j.template.background
			copy(target.Pixels, tpl.Pixels[(lo-j.y)*s.Width:(hi-j.y)*s.Width])
			target.Paint(j.commands, &r.painter.Corners)
		}
	}
	if n > 1 {
		var wg sync.WaitGroup
		for i := 1; i < n; i++ {
			wg.Add(1)
			go func(i int) { defer wg.Done(); draw(i, n) }(i)
		}
		draw(0, n)
		wg.Wait()
	} else if n == 1 {
		draw(0, 1)
	}
	for _, j := range r.jobs {
		r.painted += max(0, min(s.Height, j.y+j.h)-max(0, j.y)) * s.Width
	}
	r.previous, r.next = r.next, r.previous
	r.valid = true
	// Merge damage if the entire viewport moved; copy or render covered all rows.
	if shift != 0 || force {
		return []image.Rectangle{image.Rect(0, 0, s.Width, s.Height)}, nil
	}
	return r.dirty, nil
}

func TestFastJumpOracle(t *testing.T) {
	if os.Getenv("VOA_FAST_ORACLE") == "" {
		t.Skip("VOA_FAST_ORACLE=1")
	}
	n, _ := strconv.Atoi(os.Getenv("VOA_STRESS_ROWS"))
	if n == 0 {
		n = 1000000
	}
	w, a, e := ui.OpenRenderer("fast oracle", stressWidth, stressHeight, ui.Auto)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	defer a.Close()
	reference := platform.NewOwnPainter(a)
	defer reference.Close()
	p := platform.NewOwnPainter(a)
	p.EnablePooledShaping()
	defer p.Close()
	direct, e := platform.OpenOwnWindowSurface(stressWidth, stressHeight)
	if e != nil {
		t.Fatal(e)
	}
	defer direct.Close()
	x := newOwnProjection(n, 12345600)
	r := newFastRaster(p, 4)
	full := ownraster.New(stressWidth, stressHeight)
	target := ownraster.New(stressWidth, stressHeight)
	acts := stressActions()
	rng := rand.New(rand.NewSource(9926))
	for i := range 300 {
		switch i % 6 {
		case 0:
			acts = append(acts, stressAction{"jump", rng.Intn(n*64 - 820)})
		case 1:
			acts = append(acts, stressAction{"scroll", rng.Intn(261) - 130})
		case 2:
			acts = append(acts, stressAction{"edit", 1})
		case 3:
			acts = append(acts, stressAction{"hover", rng.Intn(2)})
		case 4:
			acts = append(acts, stressAction{"scroll", rng.Intn(119) - 59})
		case 5:
			acts = append(acts, stressAction{"edit", -1})
		}
	}
	dir := os.Getenv("VOA_FAST_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	if e = os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	// Separate direct-memory and native renderers so neither may incorrectly reuse
	// pixels painted by the other. Both are checked against full-root repaint.
	native := newFastRaster(p, 4)
	for i := 0; i <= len(acts); i++ {
		if i > 0 {
			x.step(acts[i-1])
		}
		s := x.scene()
		tree, e := scene.MountScene(s.Root, nil)
		if e != nil {
			t.Fatal(e)
		}
		cmds, e := reference.Compile(tree.Root, scene.Rect{W: stressWidth, H: stressHeight})
		if e != nil {
			t.Fatal(e)
		}
		full.Clear(0x020617)
		full.Paint(cmds, &reference.Corners)
		force := i%31 == 0
		if force {
			target.Clear(0xab1234)
		} // simulate discarded/changed backing surface.
		if _, e = r.draw(target, s, force); e != nil {
			t.Fatal(i, e)
		}
		if !slices.Equal(target.Pixels, full.Pixels) {
			n := 0
			first := -1
			for j := range target.Pixels {
				if target.Pixels[j] != full.Pixels[j] {
					n++
					if first < 0 {
						first = j
					}
				}
			}
			saveOwn(t, filepath.Join(dir, "full-failed.png"), full)
			saveOwn(t, filepath.Join(dir, "fast-failed.png"), target)
			t.Fatalf("frame %d mismatch %d pixels first %d,%d", i, n, first%stressWidth, first/stressWidth)
		}
		if _, e = direct.Render(stressWidth, stressHeight, func(f *ownraster.Surface, fresh bool) ([]image.Rectangle, error) {
			return native.draw(f, s, fresh || force)
		}); e != nil {
			t.Fatal(i, e)
		}
		if e = direct.Verify(full); e != nil {
			t.Fatal(i, e)
		}
		if i == 0 || i == 10 || i == 17 || i == len(acts) {
			saveOwn(t, filepath.Join(dir, fmt.Sprintf("fast-%03d.png", i)), target)
		}
	}
	t.Logf("%d exact full-frame Go and native surface comparisons, %d compiled templates, %d cache hits, %d shifted pixels, %d rasterized", len(acts)+1, r.compiled, r.hits, r.moved, r.painted)
}
func TestFastJumpBench(t *testing.T) {
	if os.Getenv("VOA_FAST_BENCH") == "" {
		t.Skip("VOA_FAST_BENCH=1")
	}
	n, _ := strconv.Atoi(os.Getenv("VOA_STRESS_ROWS"))
	if n == 0 {
		n = 10000000
	}
	count, _ := strconv.Atoi(os.Getenv("VOA_STRESS_MEASURE"))
	if count == 0 {
		count = 200
	}
	workers, _ := strconv.Atoi(os.Getenv("VOA_OWN_WORKERS"))
	if workers == 0 {
		workers = 2
	}
	directMode := os.Getenv("VOA_OWN_NATIVE") == "2"
	w, a, e := ui.OpenRenderer("fast viewport", stressWidth, stressHeight, ui.Auto)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	defer a.Close()
	p := platform.NewOwnPainter(a)
	p.EnablePooledShaping()
	defer p.Close()
	r := newFastRaster(p, workers)
	var direct *platform.OwnWindowSurface
	if directMode {
		direct, e = platform.OpenOwnWindowSurface(stressWidth, stressHeight)
		if e != nil {
			t.Fatal(e)
		}
		defer direct.Close()
	}
	var frame, copyTarget *ownraster.Surface
	if !directMode {
		frame = ownraster.New(stressWidth, stressHeight)
		copyTarget = ownraster.New(stressWidth, stressHeight)
	}
	x := newOwnProjection(n, 12345600)
	actions := stressActions()
	total, edit, scroll, jump := []time.Duration{}, []time.Duration{}, []time.Duration{}, []time.Duration{}
	var before, after runtime.MemStats
	onlyJump := os.Getenv("VOA_JUMPS_ONLY") == "1"
	presented := 0
	for i := range count + 20 {
		if i == 20 {
			runtime.GC()
			runtime.ReadMemStats(&before)
		}
		act := actions[i%len(actions)]
		if onlyJump {
			act = stressAction{"jump", 1234567 + i*791869}
		}
		if act.kind == "jump" {
			act.amount = (act.amount + i*928331) % (n*64 - 2000)
		}
		start := time.Now()
		x.step(act)
		s := x.scene()
		if directMode {
			var p int
			p, e = direct.Render(stressWidth, stressHeight, func(f *ownraster.Surface, force bool) ([]image.Rectangle, error) { return r.draw(f, s, force) })
			presented += p
		} else {
			_, e = r.draw(frame, s, false)
			copy(copyTarget.Pixels, frame.Pixels)
			presented += stressWidth * stressHeight
		}
		if e != nil {
			t.Fatal(i, e)
		}
		d := time.Since(start)
		if i < 20 {
			continue
		}
		total = append(total, d)
		switch act.kind {
		case "edit", "hover":
			edit = append(edit, d)
		case "scroll":
			scroll = append(scroll, d)
		case "jump":
			jump = append(jump, d)
		}
	}
	runtime.ReadMemStats(&after)
	stats := func(a []time.Duration) string {
		if len(a) == 0 {
			return "n/a"
		}
		slices.Sort(a)
		return fmt.Sprintf("%v/%v/%v", a[(len(a)-1)/2], a[(len(a)-1)*95/100], a[(len(a)-1)*99/100])
	}
	t.Logf("rows=%d direct=%v workers=%d jumpOnly=%v p50/p95/p99 total=%s edit=%s scroll=%s jump=%s bytes/op=%d allocs/op=%d templates=%d hits=%d moved=%d painted=%d presented=%d", n, directMode, workers, onlyJump, stats(total), stats(edit), stats(scroll), stats(jump), (after.TotalAlloc-before.TotalAlloc)/uint64(count), (after.Mallocs-before.Mallocs)/uint64(count), r.compiled, r.hits, r.moved, r.painted, presented)
	runtime.KeepAlive(x)
	runtime.KeepAlive(r)
}
