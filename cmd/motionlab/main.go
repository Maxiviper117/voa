package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/Maxiviper117/voa/demo/pages"
	"github.com/Maxiviper117/voa/motion"
	"github.com/Maxiviper117/voa/ui"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Animated associates a rendered node with its transform and opacity tracks.
type Animated struct {
	node                        *ui.Node
	x, y, scale, opacity, angle *motion.Track
}

// Lab coordinates the motion engine, demo controls and prepared atlas geometry.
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

// Build creates the motion demo and binds its controls to the given atlas.
func Build(atlas *ui.AtlasRenderer) *Lab {
	l := &Lab{e: motion.New(), atlas: atlas, dirty: true, builds: 1}
	page := pages.NewMotionLab(pages.MotionActions{
		Retarget: func() {
			l.springRight = !l.springRight
			goal := 0.
			if l.springRight {
				goal = 280
			}
			l.spring.x.To(goal, motion.DefaultSpring)
		},
		Play: l.Play, Reorder: l.Reorder,
		Reset: func() { l.drag.x.To(0, motion.DefaultSpring) },
	})
	l.root = page.Root
	l.spring = l.animate(page.Spring)
	for _, node := range page.Timeline.Children {
		l.stagger = append(l.stagger, l.animate(node))
	}
	l.tileRow = page.Tiles
	for _, node := range l.tileRow.Children {
		l.tiles = append(l.tiles, l.animate(node))
	}
	l.drag = l.animate(page.Drag)
	return l
}

// Play starts the demo's animation sequence.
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

// Reorder rearranges cards and animates them from their previous positions.
func (l *Lab) Reorder() {
	l.old = map[*ui.Node][3]float64{}
	for _, a := range l.tiles {
		l.old[a.node] = [3]float64{a.node.Bounds.X + a.x.Value(), a.node.Bounds.Y + a.y.Value(), a.x.Velocity()}
	}
	c := l.tileRow.Children
	l.tileRow.Children = []*ui.Node{c[len(c)-1], c[0], c[1]}
	l.dirty = true
}

// Prepare prepares the current scene geometry for subsequent motion frames.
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

// Pointer routes pointer input to the interactive motion demo.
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
