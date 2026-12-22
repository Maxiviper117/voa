package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/Maxiviper117/voa/motion"
	"github.com/Maxiviper117/voa/ui"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type Animated struct {
	node                        *ui.Node
	x, y, scale, opacity, angle *motion.Track
}
type Lab struct {
	e                            *motion.Engine
	root                         *ui.Node
	atlas                        *ui.AtlasRenderer
	spring, drag                 *Animated
	stagger, tiles               []*Animated
	layers                       []*Animated
	tileRow                      *ui.Node
	springRight                  bool
	dirty                        bool
	old                          map[*ui.Node][3]float64
	dragging                     bool
	originX, originOffset, lastX float64
	lastTime                     time.Duration
	builds, signalRuns           int
	statePrepUploads             int
}

func (l *Lab) animate(n *ui.Node) *Animated {
	a := &Animated{n, l.e.Track(0), l.e.Track(0), l.e.Track(1), l.e.Track(1), l.e.Track(0)}
	l.layers = append(l.layers, a)
	return a
}
func (l *Lab) poses() []ui.LayerPose {
	out := make([]ui.LayerPose, 0, len(l.layers))
	for _, a := range l.layers {
		out = append(out, ui.LayerPose{Node: a.node, X: a.x.Value(), Y: a.y.Value(), Scale: a.scale.Value(), Angle: a.angle.Value(), Opacity: a.opacity.Value()})
	}
	return out
}
func centerText(x string) *ui.Node {
	return ui.Box("w-24 h-12 bg-zinc-950 rounded-md items-center justify-center", ui.Text(x, "text-sm font-semibold text-white"))
}
func Build(atlas *ui.AtlasRenderer) *Lab {
	l := &Lab{e: motion.New(), atlas: atlas, dirty: true, builds: 1}
	label := func(t string) *ui.Node { return ui.Text(t, "text-sm text-zinc-500") }
	heading := func(t string) *ui.Node { return ui.Text(t, "text-xl font-semibold text-zinc-950") }
	card := func(children ...*ui.Node) *ui.Node {
		return ui.Box("flex-1 h-72 bg-white border border-zinc-200 rounded-xl p-5 gap-3", children...)
	}
	l.spring = l.animate(centerText("Spring"))
	springTrack := ui.Box("h-20 flex-row items-center bg-zinc-100 rounded-lg px-3", l.spring.node)
	spring := card(heading("Interruptible spring"), label("Retarget anytime. Momentum is preserved."), springTrack, ui.Box("flex-row", ui.Button("Retarget spring", "w-40 h-10 bg-zinc-950 text-white rounded-md text-sm font-semibold", func() {
		l.springRight = !l.springRight
		goal := 0.
		if l.springRight {
			goal = 280
		}
		l.spring.x.To(goal, motion.DefaultSpring)
	})), label("Analytic damped oscillator / independent clock"))
	var st []*ui.Node
	for _, t := range []string{"01", "02", "03"} {
		n := ui.Box("w-28 h-20 bg-zinc-950 rounded-lg items-center justify-center", ui.Text(t, "text-2xl font-semibold text-white"))
		l.stagger = append(l.stagger, l.animate(n))
		st = append(st, n)
	}
	timeline := card(heading("Staggered timeline"), label("Three layers, offset in time, multiple tracks."), ui.Box("flex-row h-20 gap-3", st...), ui.Box("flex-row", ui.Button("Play sequence", "w-36 h-10 bg-zinc-950 rounded-md text-white text-sm font-semibold", l.Play)), label("Translation + opacity + scale"))
	l.tileRow = ui.Box("flex-row gap-3 h-16")
	for _, title := range []string{"Alpha", "Beta", "Gamma"} {
		n := ui.Box("w-32 h-16 bg-zinc-100 border border-zinc-300 rounded-lg items-center justify-center", ui.Text(title, "text-sm font-semibold text-zinc-950"))
		l.tiles = append(l.tiles, l.animate(n))
		l.tileRow.Children = append(l.tileRow.Children, n)
	}
	layout := card(heading("Layout transitions"), label("Reorder keyed layers with FLIP offsets."), l.tileRow, ui.Box("flex-row", ui.Button("Reorder cards", "w-36 h-10 bg-zinc-950 rounded-md text-white text-sm font-semibold", l.Reorder)), label("Same node instances, animated new positions"))
	l.drag = l.animate(centerText("Drag"))
	dragTrack := ui.Box("h-20 flex-row items-center bg-zinc-100 rounded-lg px-3", l.drag.node)
	gesture := card(heading("Gesture snap"), label("Drag the thumb; release with velocity."), dragTrack, ui.Box("flex-row", ui.Button("Reset gesture", "w-36 h-10 bg-zinc-950 rounded-md text-white text-sm font-semibold", func() { l.drag.x.To(0, motion.DefaultSpring) })), label("Pointer input + velocity-driven spring"))
	l.root = ui.Box("bg-white p-8 gap-4", ui.Box("flex-row justify-between items-center h-16", ui.Box("gap-1", ui.Text("Motion lab", "text-3xl font-semibold text-zinc-950"), label("Native animation engine • render-clock driven")), ui.Box("flex-row items-center gap-2", ui.Icon("lucide/zap", "w-5 h-5 text-zinc-700"), ui.Text("SIGNAL UI / MOTION", "text-xs font-mono text-zinc-500"))), ui.Box("flex-row gap-4 h-72", spring, timeline), ui.Box("flex-row gap-4 h-72", layout, gesture), ui.Text("Cached shapes and glyphs  /  No component rerender on animation ticks", "text-xs font-mono text-zinc-500"))
	return l
}
func (l *Lab) Play() {
	for i, a := range l.stagger {
		a.y.Set(16)
		a.opacity.Set(.12)
		a.scale.Set(.82)
		delay := time.Duration(i) * 90 * time.Millisecond
		spr := motion.DefaultSpring
		a.y.Timeline(motion.Cue{After: delay, Target: 0, Spring: &spr})
		a.scale.Timeline(motion.Cue{After: delay, Target: 1, Spring: &spr})
		a.opacity.Timeline(motion.Cue{After: delay, Target: 1, Duration: 300 * time.Millisecond, Ease: motion.EaseOut})
	}
}
func (l *Lab) Reorder() {
	l.old = map[*ui.Node][3]float64{}
	for _, a := range l.tiles {
		l.old[a.node] = [3]float64{a.node.Bounds.X + a.x.Value(), a.node.Bounds.Y + a.y.Value(), a.x.Velocity()}
	}
	c := l.tileRow.Children
	l.tileRow.Children = []*ui.Node{c[len(c)-1], c[0], c[1]}
	l.dirty = true
}
func (l *Lab) Prepare() error {
	if !l.dirty {
		return nil
	}
	st, err := l.atlas.PrepareMotionScene(l.root)
	if err != nil {
		return err
	}
	l.statePrepUploads += st.UploadBytes
	if l.old != nil {
		for _, a := range l.tiles {
			old := l.old[a.node]
			dx, dy := motion.Flip(old[0], old[1], a.node.Bounds.X, a.node.Bounds.Y)
			a.x.Drag(dx, old[2])
			a.y.Set(dy)
			a.x.To(0, motion.DefaultSpring)
			a.y.To(0, motion.DefaultSpring)
		}
		l.old = nil
	}
	l.dirty = false
	return nil
}
func (l *Lab) Pointer(kind int, x, y float64) {
	d := l.drag.node.Bounds
	switch kind {
	case 2:
		if x >= d.X+l.drag.x.Value() && x < d.X+d.W+l.drag.x.Value() && y >= d.Y && y < d.Y+d.H {
			l.dragging = true
			l.originX = x
			l.originOffset = l.drag.x.Value()
			l.lastX = x
			l.lastTime = l.e.Now
			l.drag.x.Drag(l.originOffset, 0)
		}
	case 3:
		if l.dragging {
			dt := (l.e.Now - l.lastTime).Seconds()
			v := 0.
			if dt > 0 {
				v = (x - l.lastX) / dt
			}
			l.drag.x.Drag(max(0, min(280, l.originOffset+x-l.originX)), max(-1500, min(1500, v)))
			l.lastX = x
			l.lastTime = l.e.Now
		}
	case 4:
		if l.dragging {
			l.dragging = false
			goal := 0.
			if l.drag.x.Value()+l.drag.x.Velocity()*.07 > 140 {
				goal = 280
			}
			l.drag.x.To(goal, motion.DefaultSpring)
		} else {
			l.root.Click(x, y)
		}
	}
}
func med(v []float64) float64 { sort.Float64s(v); return v[len(v)/2] }
func main() {
	out := flag.String("capture", "", "capture frames and report")
	flag.Parse()
	w, err := ui.OpenBackend("Voa / Motion lab", 1160, 780, true)
	if err != nil {
		log.Fatal(err)
	}
	defer w.Close()
	a, err := ui.NewAtlasRenderer(w)
	if err != nil {
		log.Fatal(err)
	}
	defer a.Close()
	must := func(e error) {
		if e != nil {
			log.Fatal(e)
		}
	}
	l := Build(a)
	must(l.Prepare())
	draw := func(path string) ui.AtlasStats { st, e := a.MotionFrame(l.poses(), path); must(e); return st }
	draw("")
	if *out == "" {
		start := time.Now()
		for {
			l.e.AdvanceTo(time.Since(start))
			kind, x, y := w.PointerEvent(8)
			if kind == 1 {
				return
			}
			l.Pointer(kind, x, y)
			must(l.Prepare())
			draw("")
		}
	}
	must(os.MkdirAll(filepath.Join(*out, "frames"), 0755))
	click := func(name string) {
		n := l.root.Find(name)
		if n == nil {
			log.Fatal(name)
		}
		b := n.Bounds
		must(w.InjectPointer(4, b.X+b.W/2, b.Y+b.H/2, l.Pointer))
	}
	var times []float64
	bytes := 0
	frames := 0
	geometry := 0
	var interruption bool
	var flipChecked bool
	for i := 0; i < 480; i++ {
		at := time.Duration(i) * time.Second / 120
		l.e.AdvanceTo(at)
		switch i {
		case 8:
			click("Retarget spring")
			click("Play sequence")
		case 29:
			x, v := l.spring.x.Value(), l.spring.x.Velocity()
			click("Retarget spring")
			interruption = x == l.spring.x.Value() && v == l.spring.x.Velocity() && v > 0
			if !interruption {
				log.Fatal("spring discontinuity")
			}
		case 85:
			previous := map[*ui.Node]float64{}
			for _, t := range l.tiles {
				previous[t.node] = t.node.Bounds.X + t.x.Value()
			}
			click("Reorder cards")
			must(l.Prepare())
			flipChecked = true
			for _, t := range l.tiles {
				if math.Abs(t.node.Bounds.X+t.x.Value()-previous[t.node]) > .001 {
					log.Fatal("FLIP jump")
				}
			}
		case 155:
			b := l.drag.node.Bounds
			must(w.InjectPointer(2, b.X+30, b.Y+20, l.Pointer))
		case 162, 169, 176:
			b := l.drag.node.Bounds
			must(w.InjectPointer(3, b.X+30+float64(i-155)*9, b.Y+20, l.Pointer))
		case 181:
			b := l.drag.node.Bounds
			must(w.InjectPointer(4, b.X+30+190, b.Y+20, l.Pointer))
		}
		must(l.Prepare())
		start := time.Now()
		st := draw("")
		elapsed := float64(time.Since(start)) / float64(time.Millisecond)
		if i >= 8 {
			times = append(times, elapsed)
			bytes += st.UploadBytes
			geometry = max(geometry, st.GeometryCalls)
		}
		if i%4 == 0 {
			draw(filepath.Join(*out, "frames", fmt.Sprintf("%04d.png", frames)))
			frames++
		}
		if i == 175 {
			draw(filepath.Join(*out, "motion-lab.png"))
		}
	}
	if bytes != 0 || l.builds != 1 || !interruption || !flipChecked || l.drag.x.Value() != 280 || l.spring.x.Value() != 0 || l.e.Active() {
		log.Fatalf("motion end mismatch: bytes=%d builds=%d drag=%v spring=%v active=%v", bytes, l.builds, l.drag.x.Value(), l.spring.x.Value(), l.e.Active())
	}
	backend, device := w.Backend()
	report := map[string]any{"renderer": backend, "device": device, "simulation_hz": 120, "video_fps": 30, "timed_frames": len(times), "motion_frame_median_ms": med(times), "motion_frame_p95_ms": times[int(.95*float64(len(times)-1))], "motion_frame_atlas_upload_bytes": bytes, "scene_builds": l.builds, "geometry_calls_per_frame": geometry, "initial_and_layout_atlas_upload_bytes": l.statePrepUploads, "retarget_preserved_position_and_velocity": interruption, "flip_no_jump": flipChecked, "pointer_snap": l.drag.x.Value()}
	b, e := json.MarshalIndent(report, "", "  ")
	must(e)
	must(os.WriteFile(filepath.Join(*out, "motion-benchmark.json"), b, 0644))
	fmt.Println(string(b))
}
