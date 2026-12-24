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
	"unicode/utf8"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
	"github.com/Maxiviper117/voa/ui"
)

const slotCapacity = 32

// Refill only the render-owned viewport scratch, leaving the persistent model immutable.
func packedStep(x *ownProjection, a stressAction) {
	if a.kind != "scroll" && a.kind != "jump" {
		x.step(a)
		return
	}
	x.rev++
	if a.kind == "scroll" {
		x.offset = capScroll(int64(x.offset)+int64(a.amount), x.rows.total())
	} else {
		x.offset = capScroll(int64(a.amount), x.rows.total())
	}
	i, top := x.rows.at(x.offset)
	v := x.visible[:0]
	for ; i < x.rows.size && top < x.offset+stressHeight; i++ {
		record := x.rows.get(i)
		v = append(v, visibleStressRow{i, top, record})
		top += uint64(record.height)
	}
	x.visible = v
	if a.kind == "jump" {
		x.focus = chooseStressFocus(v)
		x.hover = false
	} else if !visibleFocus(v, x.focus) {
		x.focus = -1
		x.hover = false
	}
}

type packedSlot struct {
	id, y, h     int
	record       stressRecord
	focus, hover bool
}
type packedJob struct {
	y, h     int
	template *fastTemplate
	commands []ownraster.Command
}
type packedRaster struct {
	templates                      *fastRaster
	p                              *platform.OwnPainter
	previous                       [slotCapacity]packedSlot
	previousCount                  int
	previousOffset                 uint64
	next                           [slotCapacity]packedSlot
	jobs                           [slotCapacity]packedJob
	jobCount                       int
	scratch                        platform.OwnSlotScratch
	idbuf                          [32]byte
	damage                         [slotCapacity + 1]image.Rectangle
	damageCount                    int
	allDamage                      [1]image.Rectangle
	frame                          *ownraster.Surface
	active                         int
	workers                        int
	work                           chan int
	done                           chan struct{}
	workerWG                       sync.WaitGroup
	valid                          bool
	compiled, moved, painted, full int
}

func newPackedRaster(p *platform.OwnPainter, workers int) *packedRaster {
	r := &packedRaster{p: p, templates: newFastRaster(p, 1), workers: max(1, workers)}
	for i := range r.jobs {
		r.jobs[i].commands = make([]ownraster.Command, 0, 128)
	}
	if r.workers > 1 {
		r.work = make(chan int, r.workers-1)
		r.done = make(chan struct{}, r.workers-1)
		work := r.work
		done := r.done
		for i := 1; i < r.workers; i++ {
			r.workerWG.Add(1)
			go func() {
				defer r.workerWG.Done()
				for id := range work {
					r.paint(id, r.active)
					done <- struct{}{}
				}
			}()
		}
	}
	return r
}
func (r *packedRaster) close() {
	if r.work != nil {
		close(r.work)
		r.workerWG.Wait()
		r.work = nil
	}
}
func slotKey(row packedSlot, width int) fastTemplateKey {
	bg := stressCompiled.rowEven
	if row.id%2 == 1 {
		bg = stressCompiled.rowOdd
	}
	mask := expCondition(0)
	if row.focus {
		mask = expFocused
		if row.hover {
			mask |= expHovered
		}
	}
	return fastTemplateKey{W: width, H: row.h, Row: bg, Kind: [3]string{"text", "input", "text"}, Slots: [3]style.Style{stressCompiled.label, stressCompiled.editor.resolve(mask), stressCompiled.status}}
}

// fillID writes the same # plus seven-digit minimum format used by stressScene.
func fillID(buf *[32]byte, n int) []byte {
	i := len(buf)
	for {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
		if n == 0 && len(buf)-i >= 7 {
			break
		}
	}
	i--
	buf[i] = '#'
	return buf[i:]
}
func (r *packedRaster) prepareTemplates() error {
	// Prewarm the bounded style family and standard numeric/text glyphs; no row
	// content is prebuilt. Cold styles/glyphs outside this family may allocate.
	for h := 48; h <= 80; h += 8 {
		for parity := 0; parity < 2; parity++ {
			for state := 0; state < 3; state++ {
				row := packedSlot{id: parity, h: h, focus: state > 0, hover: state > 1}
				t, e := r.templates.template(slotKey(row, stressWidth))
				if e != nil {
					return e
				}
				var e1 error
				out := r.jobs[0].commands[:0]
				out, e1 = r.p.EmitSlot(out, t.root.Children[0], "", []byte("#0123456789"), -1, &r.scratch)
				if e1 != nil {
					return e1
				}
				out, e1 = r.p.EmitSlot(out, t.root.Children[1], "Task 0123456789x", nil, 16, &r.scratch)
				if e1 != nil {
					return e1
				}
				out, e1 = r.p.EmitSlot(out, t.root.Children[2], "Open", nil, -1, &r.scratch)
				if e1 != nil {
					return e1
				}
				out, e1 = r.p.EmitSlot(out, t.root.Children[2], "Done", nil, -1, &r.scratch)
				if e1 != nil {
					return e1
				}
				r.jobs[0].commands = out[:0]
			}
		}
	}
	return nil
}
func (r *packedRaster) paint(start, step int) {
	f := r.frame
	for i := start; i < r.jobCount; i += step {
		j := &r.jobs[i]
		lo, hi := max(0, j.y), min(f.H, j.y+j.h)
		target := ownraster.Surface{W: f.W, H: hi - lo, Pixels: f.Pixels[lo*f.W : hi*f.W]}
		copy(target.Pixels, j.template.background.Pixels[(lo-j.y)*f.W:(hi-j.y)*f.W])
		target.Paint(j.commands, &r.p.Corners)
	}
}
func (r *packedRaster) draw(frame *ownraster.Surface, x *ownProjection, force bool) ([]image.Rectangle, error) {
	if frame.W != stressWidth || frame.H != stressHeight || len(x.visible) > slotCapacity {
		return nil, fmt.Errorf("invalid packed viewport")
	}
	if !r.valid {
		force = true
	}
	shift := 0
	if !force {
		d := int64(r.previousOffset) - int64(x.offset)
		if d <= -int64(frame.H) || d >= int64(frame.H) {
			force = true
		} else {
			shift = int(d)
		}
	}
	edge := 0
	r.jobCount = 0
	r.damageCount = 0
	for i, v := range x.visible {
		row := packedSlot{id: v.id, y: int(int64(v.top) - int64(x.offset)), h: int(v.record.height), record: v.record, focus: v.id == x.focus}
		row.hover = row.focus && x.hover
		if row.h < 40 || row.y >= frame.H {
			r.valid = false
			return nil, fmt.Errorf("unsupported row size")
		}
		lo, hi := max(0, row.y), min(frame.H, row.y+row.h)
		if lo != edge || hi <= lo {
			r.valid = false
			return nil, fmt.Errorf("invalid viewport ownership")
		}
		edge = hi
		r.next[i] = row
		reuse := false
		if !force {
			for j := 0; j < r.previousCount; j++ {
				old := r.previous[j]
				if old.id != row.id {
					continue
				}
				reuse = old.record == row.record && old.focus == row.focus && old.hover == row.hover && old.h == row.h && old.y+shift == row.y && lo-shift >= max(0, old.y) && hi-shift <= min(frame.H, old.y+old.h)
				break
			}
		}
		if reuse {
			continue
		}
		t, e := r.templates.template(slotKey(row, frame.W))
		if e != nil {
			r.valid = false
			return nil, e
		}
		j := &r.jobs[r.jobCount]
		cmds := j.commands[:0]
		cmds, e = r.p.EmitSlot(cmds, t.root.Children[0], "", fillID(&r.idbuf, row.id+1), -1, &r.scratch)
		if e != nil {
			r.valid = false
			return nil, e
		}
		// Slots are disjoint, so the caret and text may be emitted together without
		// affecting painter order. Focus means caret at the end of the title.
		caret := -1
		if row.focus {
			caret = utf8.RuneCountInString(row.record.title)
		}
		cmds, e = r.p.EmitSlot(cmds, t.root.Children[1], row.record.title, nil, caret, &r.scratch)
		if e != nil {
			r.valid = false
			return nil, e
		}
		status := "Open"
		if row.record.done {
			status = "Done"
		}
		cmds, e = r.p.EmitSlot(cmds, t.root.Children[2], status, nil, -1, &r.scratch)
		if e != nil {
			r.valid = false
			return nil, e
		}
		if row.y < lo {
			delta := row.y - lo
			for i := range cmds {
				if cmds[i].Mask != nil {
					cmds[i].Y += delta
					cmds[i].Clip = cmds[i].Clip.Add(image.Pt(0, delta))
				} else {
					cmds[i].Box.Y += float64(delta)
				}
			}
		}
		j.template = t
		j.commands = cmds
		j.y, j.h = row.y, row.h
		r.jobCount++
		r.damage[r.damageCount] = image.Rect(0, lo, frame.W, hi)
		r.damageCount++
		r.painted += (hi - lo) * frame.W
	}
	if edge != frame.H {
		r.valid = false
		return nil, fmt.Errorf("invalid viewport coverage")
	}
	if !force && shift != 0 {
		lo, hi := max(0, shift), min(frame.H, frame.H+shift)
		copy(frame.Pixels[lo*frame.W:hi*frame.W], frame.Pixels[(lo-shift)*frame.W:(hi-shift)*frame.W])
		r.moved += (hi - lo) * frame.W
	}
	r.frame = frame
	r.active = min(r.workers, r.jobCount)
	if r.active > 1 {
		// Workers are persistent; work is scheduled with integer indices, not new
		// goroutines or per-job closures. Completion is mandatory before unlocking.
		for i := 1; i < r.active; i++ {
			r.work <- i
		}
		r.paint(0, r.active)
		for i := 1; i < r.active; i++ {
			<-r.done
		}
	} else if r.active == 1 {
		r.paint(0, 1)
	}
	r.frame = nil
	r.previous, r.next = r.next, r.previous
	r.previousCount = len(x.visible)
	r.previousOffset = x.offset
	r.valid = true
	if force || shift != 0 {
		r.allDamage[0] = image.Rect(0, 0, frame.W, frame.H)
		r.full++
		return r.allDamage[:], nil
	}
	return r.damage[:r.damageCount], nil
}

func TestPackedSlotOracle(t *testing.T) {
	if os.Getenv("VOA_PACKED_ORACLE") == "" {
		t.Skip("VOA_PACKED_ORACLE=1")
	}
	n, _ := strconv.Atoi(os.Getenv("VOA_STRESS_ROWS"))
	if n == 0 {
		n = 1000000
	}
	w, a, e := ui.OpenRenderer("packed oracle", stressWidth, stressHeight, ui.Auto)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	defer a.Close()
	p := platform.NewOwnPainter(a)
	p.EnablePooledShaping()
	defer p.Close()
	ref := platform.NewOwnPainter(a)
	defer ref.Close()
	r := newPackedRaster(p, 4)
	defer r.close()
	if e = r.prepareTemplates(); e != nil {
		t.Fatal(e)
	}
	native := newPackedRaster(p, 4)
	defer native.close()
	if e = native.prepareTemplates(); e != nil {
		t.Fatal(e)
	}
	direct, e := platform.OpenOwnWindowSurface(stressWidth, stressHeight)
	if e != nil {
		t.Fatal(e)
	}
	defer direct.Close()
	x := newOwnProjection(n, 12345600)
	oracle := newPackedStress(n, 12345600)
	full, target := ownraster.New(stressWidth, stressHeight), ownraster.New(stressWidth, stressHeight)
	actions := stressActions()
	rng := rand.New(rand.NewSource(31026))
	for i := range 300 {
		switch i % 6 {
		case 0:
			actions = append(actions, stressAction{"jump", rng.Intn(n*64 - 820)})
		case 1:
			actions = append(actions, stressAction{"scroll", rng.Intn(221) - 110})
		case 2:
			actions = append(actions, stressAction{"edit", 1})
		case 3:
			actions = append(actions, stressAction{"hover", rng.Intn(2)})
		case 4:
			actions = append(actions, stressAction{"scroll", rng.Intn(101) - 50})
		case 5:
			actions = append(actions, stressAction{"edit", -1})
		}
	}
	dir := os.Getenv("VOA_PACKED_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	if e = os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	for i := 0; i <= len(actions); i++ {
		if i > 0 {
			packedStep(x, actions[i-1])
			oracle.apply(actions[i-1])
		}
		s := oracle.snap.thaw()
		if x.offset != oracle.offset || x.focus != oracle.focus || x.hover != oracle.hover || !slices.Equal(x.visible, oracle.visible) {
			t.Fatal(i, "projection differs")
		}
		tree, e := scene.MountScene(s.Root, nil)
		if e != nil {
			t.Fatal(e)
		}
		cmds, e := ref.Compile(tree.Root, scene.Rect{W: stressWidth, H: stressHeight})
		if e != nil {
			t.Fatal(e)
		}
		full.Clear(0x020617)
		full.Paint(cmds, &ref.Corners)
		force := i%37 == 0
		if force {
			target.Clear(0x123456)
		}
		if _, e = r.draw(target, x, force); e != nil {
			t.Fatal(i, e)
		}
		if !slices.Equal(target.Pixels, full.Pixels) {
			count, first := 0, -1
			for j, v := range full.Pixels {
				if target.Pixels[j] != v {
					count++
					if first < 0 {
						first = j
					}
				}
			}
			saveOwn(t, filepath.Join(dir, "packed-failed.png"), target)
			saveOwn(t, filepath.Join(dir, "full-failed.png"), full)
			t.Fatalf("frame %d: %d mismatched pixels first at %d,%d", i, count, first%stressWidth, first/stressWidth)
		}
		if _, e = direct.Render(stressWidth, stressHeight, func(f *ownraster.Surface, fresh bool) ([]image.Rectangle, error) {
			return native.draw(f, x, fresh || force)
		}); e != nil {
			t.Fatal(i, e)
		}
		if e = direct.Verify(full); e != nil {
			t.Fatal(i, e)
		}
		if i == 0 || i == 10 || i == 17 || i == len(actions) {
			saveOwn(t, filepath.Join(dir, fmt.Sprintf("packed-%03d.png", i)), target)
		}
	}
	t.Logf("%d exact projection state, memory and native framebuffer comparisons, templates=%d", len(actions)+1, len(r.templates.templates))
}

func TestPackedSlotAllocs(t *testing.T) {
	if os.Getenv("VOA_PACKED_ORACLE") == "" {
		t.Skip("VOA_PACKED_ORACLE=1")
	}
	w, a, e := ui.OpenRenderer("allocation oracle", stressWidth, stressHeight, ui.Auto)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	defer a.Close()
	p := platform.NewOwnPainter(a)
	p.EnablePooledShaping()
	defer p.Close()
	for _, workers := range []int{1, 2} {
		r := newPackedRaster(p, workers)
		if e = r.prepareTemplates(); e != nil {
			t.Fatal(e)
		}
		direct, e := platform.OpenOwnWindowSurface(stressWidth, stressHeight)
		if e != nil {
			t.Fatal(e)
		}
		n, _ := strconv.Atoi(os.Getenv("VOA_STRESS_ROWS"))
		if n == 0 {
			n = 1000000
		}
		x := newOwnProjection(n, 12345600)
		frame := ownraster.New(stressWidth, stressHeight)
		i := 0
		render := func() {
			i++
			packedStep(x, stressAction{"jump", (1234567 + i*1720200) % (n*64 - 2000)})
			if _, e = r.draw(frame, x, false); e != nil {
				panic(e)
			}
		}
		for range 20 {
			render()
		}
		alloc := testing.AllocsPerRun(200, render)
		present := func() {
			i++
			packedStep(x, stressAction{"jump", (1234567 + i*1720200) % (n*64 - 2000)})
			if _, e = direct.Render(stressWidth, stressHeight, func(f *ownraster.Surface, force bool) ([]image.Rectangle, error) { return r.draw(f, x, force) }); e != nil {
				panic(e)
			}
		}
		for range 20 {
			present()
		}
		native := testing.AllocsPerRun(200, present)
		// Actual snapshot values generated using the same mixed actions. State
		// mutations occur outside this separate renderer-only allocation measurement.
		states := make([]ownProjection, 200)
		actions := stressActions()
		for i := range states {
			a := actions[i%len(actions)]
			if a.kind == "jump" {
				a.amount = (a.amount + i*928331) % (n*64 - 2000)
			}
			packedStep(x, a)
			states[i] = ownProjection{offset: x.offset, focus: x.focus, hover: x.hover, visible: slices.Clone(x.visible)}
		}
		idx := 0
		mixed := func() {
			s := &states[idx%len(states)]
			idx++
			if _, e = direct.Render(stressWidth, stressHeight, func(f *ownraster.Surface, force bool) ([]image.Rectangle, error) { return r.draw(f, s, force) }); e != nil {
				panic(e)
			}
		}
		for range 200 {
			mixed()
		}
		mixedAllocs := testing.AllocsPerRun(200, mixed)
		t.Logf("workers=%d full jump+projection+paint allocations=%g native jump+projection+paint+present allocations=%g mixed renderer-only allocations=%g", workers, alloc, native, mixedAllocs)
		direct.Close()
		r.close()
		if alloc != 0 || native != 0 || mixedAllocs != 0 {
			t.Errorf("hot path still allocates (workers %d)", workers)
		}
	}
}

func TestPackedSlotBench(t *testing.T) {
	if os.Getenv("VOA_PACKED_BENCH") == "" {
		t.Skip("VOA_PACKED_BENCH=1")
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
	nativeMode := os.Getenv("VOA_OWN_NATIVE") == "2"
	onlyJump := os.Getenv("VOA_JUMPS_ONLY") == "1"
	w, a, e := ui.OpenRenderer("packed slots bench", stressWidth, stressHeight, ui.Auto)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	defer a.Close()
	p := platform.NewOwnPainter(a)
	p.EnablePooledShaping()
	defer p.Close()
	r := newPackedRaster(p, workers)
	defer r.close()
	warmStart := time.Now()
	if e = r.prepareTemplates(); e != nil {
		t.Fatal(e)
	}
	t.Logf("template/glyph warmup=%v", time.Since(warmStart))
	var direct *platform.OwnWindowSurface
	if nativeMode {
		direct, e = platform.OpenOwnWindowSurface(stressWidth, stressHeight)
		if e != nil {
			t.Fatal(e)
		}
		defer direct.Close()
	}
	var frame, out *ownraster.Surface
	if !nativeMode {
		frame = ownraster.New(stressWidth, stressHeight)
		out = ownraster.New(stressWidth, stressHeight)
	}
	x := newOwnProjection(n, 12345600)
	actions := stressActions()
	// Preallocate timing sample storage to avoid contaminating hot-path allocation counts.
	total, edit, scroll, jump := make([]time.Duration, 0, count), make([]time.Duration, 0, count), make([]time.Duration, 0, count), make([]time.Duration, 0, count)
	var before, after, live runtime.MemStats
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
		packedStep(x, act)
		if nativeMode {
			_, e = direct.Render(stressWidth, stressHeight, func(f *ownraster.Surface, force bool) ([]image.Rectangle, error) { return r.draw(f, x, force) })
		} else {
			_, e = r.draw(frame, x, false)
			copy(out.Pixels, frame.Pixels)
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
	runtime.GC()
	runtime.ReadMemStats(&live)
	stats := func(v []time.Duration) string {
		if len(v) == 0 {
			return "n/a"
		}
		slices.Sort(v)
		return fmt.Sprintf("%v/%v/%v", v[(len(v)-1)/2], v[(len(v)-1)*95/100], v[(len(v)-1)*99/100])
	}
	t.Logf("rows=%d workers=%d native=%v jumpOnly=%v frames=%d p50/p95/p99 total=%s edit=%s scroll=%s jump=%s bytes/op=%.2f allocs/op=%.4f live_heap_change=%d templates=%d moved=%d painted=%d", n, workers, nativeMode, onlyJump, count, stats(total), stats(edit), stats(scroll), stats(jump), float64(after.TotalAlloc-before.TotalAlloc)/float64(count), float64(after.Mallocs-before.Mallocs)/float64(count), int64(live.HeapAlloc)-int64(before.HeapAlloc), len(r.templates.templates), r.moved, r.painted)
	runtime.KeepAlive(x)
	runtime.KeepAlive(r)
	runtime.KeepAlive(out)
}
