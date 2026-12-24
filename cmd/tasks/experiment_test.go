package main

import (
	"bytes"
	"fmt"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/internal/platform"
	engine "github.com/Maxiviper117/voa/internal/render"
	transport "github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
	"github.com/Maxiviper117/voa/ui"
)

func setupExperiment(t testing.TB, n int) (*app.Story[board, message], *expRuntime) {
	t.Helper()
	s, e := app.NewStory(tasks(n))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.Close)
	if e = s.Send(message{kind: focus, id: 3}); e != nil {
		t.Fatal(e)
	}
	raw, e := s.Scene()
	if e != nil {
		t.Fatal(e)
	}
	frozen, paths := freezeExp(raw)
	path, ok := paths["editing"]
	if !ok {
		t.Fatal("no editing binding")
	}
	x := newExpRuntime(s.Model(), frozen, path)
	return s, x
}

func TestExperimentalStyleParity(t *testing.T) {
	p := taskEditorProgram()
	for mask := expCondition(0); mask < 4; mask++ {
		old, e := style.ParseClasses(editorClass(mask))
		if e != nil {
			t.Fatal(e)
		}
		resolved, err := style.ResolveClasses(style.ControlState{FocusVisible: mask&expFocused != 0, Hover: mask&expHovered != 0}, "flex-1 h-10 text-sm rounded-lg px-3 border border-slate-700 bg-slate-950 focus-visible:border-indigo-400 hover:bg-slate-800")
		if err != nil || resolved != old {
			t.Fatalf("conditional resolver mismatch %+v %v", resolved, err)
		}
		if old != p.resolve(mask) {
			t.Fatalf("style mismatch %d: %+v %+v", mask, old, p.resolve(mask))
		}
	}
	a, b := p.resolve(expFocused), p.resolve(expFocused|expHovered)
	if phaseDiff(a, b) != expPaint {
		t.Fatal("background invalidated layout")
	}
	if _, e := compileEditor(taskTheme(), expHeight(-1)); e == nil {
		t.Fatal("invalid dimensions accepted")
	}
}
func TestExperimentalEquivalence(t *testing.T) {
	s, x := setupExperiment(t, 1200)
	first := x.mail.latest.Load()
	initial := first.thaw()
	initialRows := x.model.rows
	rng := rand.New(rand.NewSource(416))
	var edits []message
	for i := range 160 {
		e := message{kind: insert, text: []string{"x", "λ", "é", "🙂"}[rng.Intn(4)]}
		if rng.Intn(3) == 0 && x.model.caret > 0 || x.model.caret > 55 {
			e = message{kind: erase}
		}
		edits = append(edits, e)
		if e := s.Send(e); e != nil {
			t.Fatal(e)
		}
		if e := x.edit(e); e != nil {
			t.Fatal(e)
		}
		actual, err := s.Scene()
		if err != nil {
			t.Fatal(err)
		}
		proto := x.mail.latest.Load().thaw()
		if !reflect.DeepEqual(actual, proto) {
			t.Fatalf("scene mismatch at %d: want rev=%d have %d expected editor=%+v actual=%+v", i, actual.Revision, proto.Revision, findSnap(actual.Root, "editing"), findSnap(proto.Root, "editing"))
		}
		for j := range s.Model().rows {
			if s.Model().rows[j] != x.model.rows.get(j) {
				t.Fatalf("row %d changed", j)
			}
		}
	}
	if !reflect.DeepEqual(first.thaw(), initial) || initialRows.get(2).title != setupTitle(initial) {
		t.Fatal("older immutable snapshot changed")
	}
	// Consumer skips all 160 revisions and still converges to the latest node.
	var deltas []expDelta
	m := diffSnapshots(first, x.mail.latest.Load(), func(d expDelta) { deltas = append(deltas, d) })
	if len(deltas) > 1 || m.sceneVisits > 16 {
		t.Fatal("non-local diff", m)
	}
	t.Logf("160 equivalent randomized edits, skip-safe latest diff visited %d scene nodes, %d vector chunks, %d changed leaves", m.sceneVisits, m.vectorVisits, m.changes)
	// Unrelated updates trigger no evaluation and publish no new scene.
	before := x.mail.latest.Load()
	memos := x.memo.evaluations
	styles := x.styles.evaluations
	for range 100 {
		if e := x.incrementUnrelated(); e != nil {
			t.Fatal(e)
		}
	}
	if before != x.mail.latest.Load() || memos != x.memo.evaluations || styles != x.styles.evaluations {
		t.Fatal("unrelated source invalidated UI")
	}
	// Style-only update must leave the label memo untouched; never resolve full tree.
	if e := x.setHover(true); e != nil {
		t.Fatal(e)
	}
	deltas = nil
	diffSnapshots(before, x.mail.latest.Load(), func(d expDelta) { deltas = append(deltas, d) })
	if len(deltas) != 1 || deltas[0].phases != expPaint || x.memo.evaluations != memos {
		t.Fatal("style diff", deltas)
	}
}
func findSnap(n scene.SnapshotNode, key string) scene.SnapshotNode {
	if n.Key == key {
		return n
	}
	for _, c := range n.Children {
		v := findSnap(c, key)
		if v.Key != "" {
			return v
		}
	}
	return scene.SnapshotNode{}
}
func setupTitle(s scene.Scene) string { return findSnap(s.Root, "editing").Label }

func TestExperimentalDynamicDependenciesAndRollback(t *testing.T) {
	_, x := setupExperiment(t, 1200)
	m := x.model
	m.alternative = "replacement"
	memo := expMemo[string]{pick: func(r *expRead) string {
		if r.useAlternate() {
			return r.alternate()
		}
		return r.title()
	}}
	memo, _ = memo.stage(m, ^uint64(0))
	if memo.deps&(1<<sourceTitle) == 0 || memo.deps&(1<<sourceAlternative) != 0 {
		t.Fatal("initial dependencies")
	}
	m.branch = true
	memo, changed := memo.stage(m, 1<<sourceBranch)
	if !changed || memo.value != "replacement" || memo.deps&(1<<sourceTitle) != 0 {
		t.Fatal("branch dependencies not replaced")
	}
	same, changed := memo.stage(m, 1<<sourceTitle)
	if changed || same.evaluations != memo.evaluations {
		t.Fatal("obsolete source still invalidated")
	}
	// Equal derived output must prune fan-out and still commit deps.
	m.alternative = "replacement"
	equal, changed := memo.stage(m, 1<<sourceAlternative)
	if changed || equal.evaluations != memo.evaluations+1 {
		t.Fatal("equality pruning failure")
	}
	before := x.mail.latest.Load()
	old := x.model
	x.memo.pick = func(*expRead) editorValue { panic("injected selector error") }
	if e := x.edit(message{kind: insert, text: "x"}); e == nil {
		t.Fatal("injected failure survived")
	}
	if before != x.mail.latest.Load() || old.rows.root != x.model.rows.root || old.caret != x.model.caret {
		t.Fatal("partial transaction leaked")
	}
}

func TestExperimentAtomicReader(t *testing.T) {
	_, x := setupExperiment(t, 1200)
	first := x.mail.latest.Load()
	initialTitle := findSnap(first.thaw().Root, "editing").Label
	var wg sync.WaitGroup
	done := make(chan struct{})
	errs := make(chan error, 1)
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(done)
		for i := range 1000 {
			e := message{kind: insert, text: "x"}
			if i%2 != 0 {
				e = message{kind: erase}
			}
			if err := x.edit(e); err != nil {
				errs <- err
				return
			}
			if err := x.setHover(i%2 == 0); err != nil {
				errs <- err
				return
			}
		}
	}()
	old := first
	reads := 0
	finished := false
	for !finished {
		select {
		case <-done:
			finished = true
		default:
		}
		next := x.mail.latest.Load()
		if next.rev < old.rev {
			t.Fatal("revision regressed")
		}
		if next != old {
			diffSnapshots(old, next, func(d expDelta) {
				if d.after.Key != "editing" {
					t.Fatal("unexpected delta")
				}
			})
			n := findSnap(next.thaw().Root, "editing")
			if n.Label != initialTitle && n.Label != initialTitle+"x" {
				t.Fatalf("mixed snapshot: %q", n.Label)
			}
			if n.Caret != utf8.RuneCountInString(n.Label) {
				t.Fatal("partial projection")
			}
			old = next
			reads++
		}
		runtime.Gosched()
	}
	wg.Wait()
	select {
	case e := <-errs:
		t.Fatal(e)
	default:
	}
	if reads == 0 || findSnap(first.thaw().Root, "editing").Label != initialTitle {
		t.Fatal("immutability check")
	}
	t.Log("concurrent consumer observed", reads, "atomic latest snapshots, final revision", old.rev)
}

func BenchmarkExperimentEditor(b *testing.B) {
	for _, n := range []int{1200, 10000, 100000, 1000000} {
		b.Run(fmt.Sprintf("current_actor_%d", n), func(b *testing.B) {
			s, _ := setupExperiment(b, n)
			edits := []message{{kind: insert, text: "x"}, {kind: erase}}
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				if e := s.Send(edits[i%2]); e != nil {
					b.Fatal(e)
				}
			}
		})
		b.Run(fmt.Sprintf("current_with_mailbox_read_%d", n), func(b *testing.B) {
			s, _ := setupExperiment(b, n)
			edits := []message{{kind: insert, text: "x"}, {kind: erase}}
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				if e := s.Send(edits[i%2]); e != nil {
					b.Fatal(e)
				}
				if _, e := s.Scene(); e != nil {
					b.Fatal(e)
				}
			}
		})
		b.Run(fmt.Sprintf("incremental_actor_%d", n), func(b *testing.B) {
			_, x := setupExperiment(b, n)
			edits := []message{{kind: insert, text: "x"}, {kind: erase}}
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				if e := x.edit(edits[i%2]); e != nil {
					b.Fatal(e)
				}
			}
		})
		b.Run(fmt.Sprintf("incremental_with_mailbox_diff_%d", n), func(b *testing.B) {
			_, x := setupExperiment(b, n)
			old := x.mail.latest.Load()
			edits := []message{{kind: insert, text: "x"}, {kind: erase}}
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				if e := x.edit(edits[i%2]); e != nil {
					b.Fatal(e)
				}
				next := x.mail.latest.Load()
				d := diffSnapshots(old, next, func(_ expDelta) {})
				if d.changes != 1 {
					b.Fatal(d)
				}
				old = next
			}
		})
	}
}

var styleSink style.Style

func BenchmarkExperimentStyle(b *testing.B) {
	cls := "flex-1 h-10 text-sm rounded-lg px-3 border border-slate-700 bg-slate-950 focus-visible:border-indigo-400 hover:bg-slate-800"
	b.Run("class_resolver", func(b *testing.B) {
		b.ReportAllocs()
		for i := range b.N {
			got, e := style.ResolveClasses(style.ControlState{FocusVisible: true, Hover: i%2 == 0}, cls)
			if e != nil {
				b.Fatal(e)
			}
			styleSink = got
		}
	})
	b.Run("compiled_typed_resolver", func(b *testing.B) {
		program := taskEditorProgram()
		b.ReportAllocs()
		b.ResetTimer()
		for i := range b.N {
			mask := expFocused
			if i%2 == 0 {
				mask |= expHovered
			}
			styleSink = program.resolve(mask)
		}
	})
	b.Run("compiled_typed_resolver_and_diff", func(b *testing.B) {
		program := taskEditorProgram()
		old := program.resolve(expFocused)
		b.ReportAllocs()
		b.ResetTimer()
		for i := range b.N {
			mask := expFocused
			if i%2 == 0 {
				mask |= expHovered
			}
			next := program.resolve(mask)
			if phaseDiff(old, next) != expPaint {
				b.Fatal("unexpected phase")
			}
			old = next
			styleSink = next
		}
	})
}
func wideScene(n int) scene.Scene {
	s := scene.Scene{Revision: 1, Width: 1160, Height: 820, Root: scene.SnapshotNode{Key: "root", Kind: "box"}}
	s.Root.Children = make([]scene.SnapshotNode, n)
	st, _ := style.ParseClasses("h-10 text-sm text-slate-100")
	for i := range s.Root.Children {
		s.Root.Children[i] = scene.SnapshotNode{Key: fmt.Sprintf("label/%d", i), Kind: "text", Label: "A", Style: st, Caret: -1}
	}
	return s
}
func BenchmarkExperimentMountedScene(b *testing.B) {
	for _, n := range []int{1000, 10000} {
		b.Run(fmt.Sprintf("current_%d", n), func(b *testing.B) {
			s := wideScene(n)
			var m transport.Mailbox
			tree, e := scene.MountScene(s.Root, nil)
			if e != nil {
				b.Fatal(e)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				s.Revision++
				s.Root.Children = slices.Clone(s.Root.Children)
				if i%2 == 0 {
					s.Root.Children[n/2].Label = "B"
				} else {
					s.Root.Children[n/2].Label = "A"
				}
				if e = m.Publish(s); e != nil {
					b.Fatal(e)
				}
				next, _, e := m.After(0)
				if e != nil {
					b.Fatal(e)
				}
				tree, e = scene.MountScene(next.Root, tree)
				if e != nil {
					b.Fatal(e)
				}
			}
		})
		b.Run(fmt.Sprintf("persistent_%d", n), func(b *testing.B) {
			s := wideScene(n)
			tree, e := scene.MountScene(s.Root, nil)
			if e != nil {
				b.Fatal(e)
			}
			frozen, paths := freezeExp(s)
			var m expMailbox
			_ = m.publish(frozen)
			path := paths[fmt.Sprintf("label/%d", n/2)]
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				old := m.latest.Load()
				label := "B"
				if i%2 != 0 {
					label = "A"
				}
				next := old.edit(path, func(n *scene.SnapshotNode) { n.Label = label })
				if e := m.publish(next); e != nil {
					b.Fatal(e)
				}
				count := diffSnapshots(old, m.latest.Load(), func(d expDelta) { tree.Nodes[d.after.Key].Label = d.after.Label })
				if count.changes != 1 {
					b.Fatal(count)
				}
			}
		})
	}
}

func updateNative(t testing.TB, r *engine.Renderer, old, next *expSnapshot) (diffMetrics, platform.AtlasStats) {
	t.Helper()
	var stats platform.AtlasStats
	d := diffSnapshots(old, next, func(d expDelta) {
		if d.phases&expLayout != 0 || d.after.Key != "editing" {
			t.Fatal("unsupported experimental delta", d)
		}
		n := r.Tree.Nodes[d.after.Key]
		var e error
		stats, e = r.Atlas.ExperimentalPatchFixedEditor(n, d.after.Label, d.after.Caret, d.after.Style)
		if e != nil {
			t.Fatal(e)
		}
	})
	// Renderer consumes immutable typed deltas; Current.Root is intentionally
	// not used as the authority in this isolated prototype. The persistent root
	// stays in expMailbox, and Current carries only presentation metadata.
	r.Current.Revision = next.rev
	r.Current.Focus = next.focus
	r.Current.FocusToken = next.focusToken
	return d, stats
}
func pngBytes(t *testing.T, path string) []byte {
	t.Helper()
	f, e := os.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	im, e := png.Decode(f)
	if e != nil {
		t.Fatal(e)
	}
	b := im.Bounds()
	data := make([]byte, 0, b.Dx()*b.Dy()*4)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, b, a := im.At(x, y).RGBA()
			data = append(data, byte(r>>8), byte(g>>8), byte(b>>8), byte(a>>8))
		}
	}
	return data
}
func TestExperimentNative(t *testing.T) {
	if os.Getenv("VOA_EXPERIMENT_NATIVE") == "" {
		t.Skip("VOA_EXPERIMENT_NATIVE=1")
	}
	s, x := setupExperiment(t, 1200)
	initial, _ := s.Scene()
	// Equivalent inputs, same style resolution for the additional hover case.
	type pair struct {
		expected scene.Scene
		actual   *expSnapshot
	}
	steps := []pair{{initial, x.mail.latest.Load()}}
	for i := range 6 {
		e := message{kind: insert, text: []string{"x", "λ", "é"}[i/2]}
		if i%2 != 0 {
			e = message{kind: erase}
		}
		if e := s.Send(e); e != nil {
			t.Fatal(e)
		}
		if e := x.edit(e); e != nil {
			t.Fatal(e)
		}
		raw, _ := s.Scene()
		steps = append(steps, pair{raw, x.mail.latest.Load()})
	}
	if e := x.setHover(true); e != nil {
		t.Fatal(e)
	}
	raw, _ := s.Scene()
	raw.Revision = x.mail.latest.Load().rev
	var change func(*scene.SnapshotNode)
	change = func(n *scene.SnapshotNode) {
		if n.Key == "editing" {
			st, e := style.ParseClasses(editorClass(expFocused | expHovered))
			if e != nil {
				t.Fatal(e)
			}
			n.Style = st
			return
		}
		for i := range n.Children {
			change(&n.Children[i])
		}
	}
	change(&raw.Root)
	steps = append(steps, pair{raw, x.mail.latest.Load()})
	dir := os.Getenv("VOA_EXPERIMENT_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	if e := os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	for _, mode := range []string{"before", "after", "skip", "damage"} {
		w, a, e := ui.OpenRenderer("Voa incremental experiment", initial.Width, initial.Height, ui.Auto)
		if e != nil {
			t.Fatal(e)
		}
		r := engine.NewRenderer(w, a)
		if mode != "before" {
			a.EnableExperimentalFixedPatch()
		}
		if mode == "damage" {
			if err := a.EnableExperimentalDamage(); err != nil {
				t.Fatal(err)
			}
		}
		if e = r.Apply(initial); e != nil {
			a.Close()
			w.Close()
			t.Fatal(e)
		}
		old := steps[0].actual
		for i, p := range steps {
			if mode == "skip" && i > 0 && i < len(steps)-1 {
				continue
			}
			if i > 0 {
				if mode == "before" {
					if e = r.Apply(p.expected); e != nil {
						t.Fatal(e)
					}
				} else {
					d, _ := updateNative(t, r, old, p.actual)
					if d.changes != 1 {
						t.Fatal(d)
					}
					old = p.actual
				}
			}
			if _, e = r.Present(filepath.Join(dir, fmt.Sprintf("%s-%02d.png", mode, i))); e != nil {
				t.Fatal(e)
			}
			n := r.Tree.Nodes["editing"]
			if n.Label != findSnap(p.expected.Root, "editing").Label || n.Caret != findSnap(p.expected.Root, "editing").Caret {
				t.Fatal("rendered leaf diverged")
			}
			native := platform.NativeInput{Kind: 2, X: n.Bounds.X + n.Bounds.W/2, Y: n.Bounds.Y + n.Bounds.H/2}
			event, ok := r.Displayed.Event(native)
			if !ok || event.Kind != "task-3/focus" {
				t.Fatal("hit geometry", event, ok)
			}
		}
		if mode == "after" {
			n := r.Tree.Nodes["editing"]
			oldLabel, oldCaret, oldStyle := n.Label, n.Caret, n.Style
			tooLong := strings.Repeat("W", 1000)
			if _, err := a.ExperimentalPatchFixedEditor(n, tooLong, len(tooLong), oldStyle); err == nil {
				t.Fatal("over-capacity patch was accepted")
			}
			if n.Label != oldLabel || n.Caret != oldCaret || n.Style != oldStyle {
				t.Fatal("failed patch partially mutated leaf")
			}
			if _, err := r.Present(filepath.Join(dir, "failed-patch.png")); err != nil {
				t.Fatal(err)
			}
		}
		a.Close()
		w.Close()
	}
	for i := range steps {
		a := pngBytes(t, filepath.Join(dir, fmt.Sprintf("before-%02d.png", i)))
		b := pngBytes(t, filepath.Join(dir, fmt.Sprintf("after-%02d.png", i)))
		if !bytes.Equal(a, b) {
			count := 0
			for j := 0; j < len(a); j += 4 {
				if !bytes.Equal(a[j:j+4], b[j:j+4]) {
					count++
				}
			}
			t.Fatalf("native pixel mismatch frame %d: %d pixels", i, count)
		}
	}
	last := pngBytes(t, filepath.Join(dir, fmt.Sprintf("before-%02d.png", len(steps)-1)))
	for _, name := range []string{fmt.Sprintf("skip-%02d.png", len(steps)-1), "failed-patch.png"} {
		if !bytes.Equal(last, pngBytes(t, filepath.Join(dir, name))) {
			t.Fatalf("%s differed", name)
		}
	}
	for i := range steps {
		if !bytes.Equal(pngBytes(t, filepath.Join(dir, fmt.Sprintf("before-%02d.png", i))), pngBytes(t, filepath.Join(dir, fmt.Sprintf("damage-%02d.png", i)))) {
			t.Fatalf("damage pixels differ frame %d", i)
		}
	}
	t.Logf("%d matching full native RGBA captures, same click target; skipped revision, failed patch rollback and damage-only frames match", len(steps))
}

func TestExperimentNativePerf(t *testing.T) {
	if os.Getenv("VOA_EXPERIMENT_NATIVE") == "" {
		t.Skip("VOA_EXPERIMENT_NATIVE=1")
	}
	sizes := []int{1200, 100000}
	if raw := os.Getenv("VOA_EXPERIMENT_ROWS"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 10 {
			t.Fatal("bad VOA_EXPERIMENT_ROWS", raw)
		}
		sizes = []int{n}
	}
	for _, n := range sizes {
		for _, mode := range []string{"current", "incremental", "damage"} {
			t.Run(fmt.Sprintf("%s_%d", mode, n), func(t *testing.T) {
				s, x := setupExperiment(t, n)
				initial, _ := s.Scene()
				w, a, e := ui.OpenRenderer("Voa latency", initial.Width, initial.Height, ui.Auto)
				if e != nil {
					t.Fatal(e)
				}
				defer w.Close()
				defer a.Close()
				r := engine.NewRenderer(w, a)
				if mode != "current" {
					a.EnableExperimentalFixedPatch()
				}
				if mode == "damage" {
					if err := a.EnableExperimentalDamage(); err != nil {
						t.Fatal(err)
					}
				}
				if e = r.Apply(initial); e != nil {
					t.Fatal(e)
				}
				if _, e = r.Present(""); e != nil {
					t.Fatal(e)
				}
				old := x.mail.latest.Load()
				var total, appTimes, prepare, draw []time.Duration
				var before, after runtime.MemStats
				for i := range 120 {
					if i == 20 {
						runtime.GC()
						runtime.ReadMemStats(&before)
					}
					event := message{kind: insert, text: "x"}
					if i%2 != 0 {
						event = message{kind: erase}
					}
					start := time.Now()
					var next scene.Scene
					if mode == "current" {
						if e = s.Send(event); e != nil {
							t.Fatal(e)
						}
						next, e = s.Scene()
						if e != nil {
							t.Fatal(e)
						}
					} else {
						if e = x.edit(event); e != nil {
							t.Fatal(e)
						}
					}
					appEnd := time.Now()
					if mode == "current" {
						if e = r.Apply(next); e != nil {
							t.Fatal(e)
						}
					} else {
						next := x.mail.latest.Load()
						updateNative(t, r, old, next)
						old = next
					}
					prepEnd := time.Now()
					if _, e = r.Present(""); e != nil {
						t.Fatal(e)
					}
					end := time.Now()
					if i >= 20 {
						total = append(total, end.Sub(start))
						appTimes = append(appTimes, appEnd.Sub(start))
						prepare = append(prepare, prepEnd.Sub(appEnd))
						draw = append(draw, end.Sub(prepEnd))
					}
				}
				runtime.ReadMemStats(&after)
				stats := func(a []time.Duration) string { slices.Sort(a); return fmt.Sprintf("%v/%v", a[49], a[94]) }
				t.Logf("p50/p95 total=%s actor+publication=%s geometry preparation=%s present=%s Go bytes per edit=%d allocations/edit=%d", stats(total), stats(appTimes), stats(prepare), stats(draw), (after.TotalAlloc-before.TotalAlloc)/100, (after.Mallocs-before.Mallocs)/100)
				if mode == "damage" {
					t.Logf("damage metrics %+v", a.ExperimentalDamageMetrics())
				}
				if n := r.Tree.Nodes["editing"]; utf8.RuneCountInString(n.Label) != n.Caret {
					t.Fatal("caret diverged")
				}
			})
		}
	}
}

// TestExperimentMillion compares exact snapshots after real one-million-row
// reducer edits, and confirms every record in the persistent collection.
func TestExperimentMillion(t *testing.T) {
	if os.Getenv("VOA_EXPERIMENT_MILLION") == "" {
		t.Skip("VOA_EXPERIMENT_MILLION=1")
	}
	s, x := setupExperiment(t, 1_000_000)
	before := x.mail.latest.Load()
	oldRows := x.model.rows
	initial, _ := s.Scene()
	editors := 0
	var walk func(scene.SnapshotNode)
	walk = func(n scene.SnapshotNode) {
		if n.Kind == "input" {
			editors++
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(initial.Root)
	if editors != 10 {
		t.Fatal("unequal visible rows", editors)
	}
	for i := range 12 {
		e := message{kind: insert, text: "λ"}
		if i%2 != 0 {
			e = message{kind: erase}
		}
		if err := s.Send(e); err != nil {
			t.Fatal(err)
		}
		if err := x.edit(e); err != nil {
			t.Fatal(err)
		}
		raw, err := s.Scene()
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(raw, x.mail.latest.Load().thaw()) {
			t.Fatal("snapshot mismatch", i)
		}
	}
	rows := s.Model().rows
	for i, r := range rows {
		if r != x.model.rows.get(i) || r != oldRows.get(i) {
			t.Fatal("record mismatch", i)
		}
	}
	if !reflect.DeepEqual(before.thaw(), initial) {
		t.Fatal("old snapshot mutated")
	}
	t.Logf("%d logical records, %d visible editors, 12 exact snapshots, entire final collection matches", len(rows), editors)
}

// TestExperimentMillionRetainedHeap measures live Go heap, separately from
// the per-edit allocation volume. Run each mode in a fresh test process.
func TestExperimentMillionRetainedHeap(t *testing.T) {
	mode := os.Getenv("VOA_EXPERIMENT_HEAP")
	if mode == "" {
		t.Skip("set VOA_EXPERIMENT_HEAP=current or incremental")
	}
	runtime.GC()
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	if mode == "current" {
		s, err := app.NewStory(tasks(1_000_000))
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if err = s.Send(message{kind: focus, id: 3}); err != nil {
			t.Fatal(err)
		}
		built := time.Since(start)
		runtime.GC()
		runtime.GC()
		runtime.ReadMemStats(&after)
		runtime.KeepAlive(s)
		t.Logf("%s live Go heap delta=%d bytes; cold build=%v", mode, int64(after.HeapAlloc)-int64(before.HeapAlloc), built)
	} else if mode == "incremental" {
		// Baseline Story is used only to obtain identical initial geometry;
		// release it and its flat slice before measuring the retained prototype.
		build := func() *expRuntime {
			s, e := app.NewStory(tasks(1_000_000))
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			if e = s.Send(message{kind: focus, id: 3}); e != nil {
				t.Fatal(e)
			}
			raw, e := s.Scene()
			if e != nil {
				t.Fatal(e)
			}
			frozen, paths := freezeExp(raw)
			return newExpRuntime(s.Model(), frozen, paths["editing"])
		}
		x := build()
		built := time.Since(start)
		runtime.GC()
		runtime.GC()
		runtime.ReadMemStats(&after)
		runtime.KeepAlive(x)
		t.Logf("%s live Go heap delta=%d bytes; cold build including original snapshot construction=%v", mode, int64(after.HeapAlloc)-int64(before.HeapAlloc), built)
	} else {
		t.Fatal("unknown mode", mode)
	}
}
