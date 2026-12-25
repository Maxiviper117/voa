package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/Maxiviper117/voa/bridge"
	"github.com/Maxiviper117/voa/demo/pages"
	renderengine "github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/internal/threadid"
	"github.com/Maxiviper117/voa/motion"
	"github.com/Maxiviper117/voa/ui"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"time"
)

type stall struct {
	Start, End time.Time
	TID        int
	Work       uint64
}

func application(mail *bridge.Mailbox, jobs <-chan struct{}, results chan<- stall, stop <-chan struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rt := ui.NewRuntime()
	s := rt.Scope()
	defer s.Dispose()
	phase := s.State(bridge.Ready)
	generation := s.State(uint64(0))
	rev := uint64(0)
	s.Effect(func(r ui.Read) {
		rev++
		p, g := phase.Get(r), generation.Get(r)
		if !mail.Publish(bridge.Snapshot{Revision: rev, Generation: g, Phase: p, Playing: g > 0}) {
			panic("publish rejected")
		}
	})
	for {
		select {
		case <-stop:
			return
		case <-jobs:
			rt.Batch(func() { phase.Set(bridge.Busy); generation.Update(func(v uint64) uint64 { return v + 1 }) })
			t0 := time.Now()
			deadline := t0.Add(1200 * time.Millisecond)
			v := uint64(17)
			// Real sustained CPU work, no sleep and no application event processing.
			for time.Now().Before(deadline) {
				for i := 0; i < 2048; i++ {
					v = v*2862933555777941757 + 3037000493
					v ^= v >> 23
				}
			}
			t1 := time.Now()
			phase.Set(bridge.Recovered)
			select {
			case results <- stall{t0, t1, threadid.Current(), v}:
			case <-stop:
				return
			}
		}
	}
}

type sample struct {
	at       time.Time
	position float64
	revision uint64
	duration float64
	upload   int
}
type measurement struct {
	Start, End time.Time
	TID        int
	Work       uint64
}

func pctl(v []float64, q float64) float64 { sort.Float64s(v); return v[int(q*float64(len(v)-1))] }
func main() {
	out := flag.String("out", "", "report directory; test automatically")
	video := flag.Bool("video", false, "capture actual render frames (separate run)")
	probes := flag.Bool("probes", false, "capture five pixel probes during stall (separate run)")
	software := flag.Bool("software", false, "use the SDL software renderer")
	blend := flag.Bool("blend2d", false, "use the experimental Blend2D renderer")
	tiled := flag.Bool("tiled", false, "use experimental retained Blend2D tiles")
	verify := flag.Bool("verify-tiles", false, "compare each tiled frame with full repaint")
	workers := flag.Int("blend2d-workers", 1, "total Blend2D rendering threads")
	flag.Parse()
	if *tiled {
		*blend = true
	}
	// Keep window, events, GL context and renderer on one OS thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	renderTID := threadid.Current()
	w, e := ui.OpenBackend("Voa - Render isolation", 1160, 760, !*software && !*blend)
	if e != nil {
		log.Fatal(e)
	}
	defer w.Close()
	atlas, e := ui.NewAtlasRenderer(w)
	if e != nil {
		log.Fatal(e)
	}
	defer atlas.Close()
	if *blend {
		var e error
		if *tiled {
			e = atlas.UseTiledBlend2D(*workers, *verify)
		} else {
			e = atlas.UseBlend2D(*workers)
		}
		if e != nil {
			log.Fatal(e)
		}
	}
	must := func(e error) {
		if e != nil {
			log.Fatal(e)
		}
	}
	mail := &bridge.Mailbox{}
	jobs := make(chan struct{}, 1)
	results := make(chan stall, 1)
	stop := make(chan struct{})
	defer close(stop)
	go application(mail, jobs, results, stop)
	page := pages.NewIsolation(func() {
		select {
		case jobs <- struct{}{}:
		default:
		}
	})
	// Warm the glyph atlas for every application badge before timing.
	for _, p := range []string{"BLOCKED", "RECOVERED", "READY"} {
		page.Phase.Label = p
		_, e = atlas.PrepareMotionScene(page.Root)
		must(e)
	}
	engine := motion.New()
	x := engine.Track(0)
	angle := engine.Track(0)
	poses := func() []ui.LayerPose {
		return []ui.LayerPose{{Node: page.Thumb, X: x.Value(), Scale: 1, Opacity: 1}, {Node: page.Spinner, Scale: 1, Opacity: 1, Angle: angle.Value()}}
	}
	render := func(path string) ui.AtlasStats {
		v, e := renderengine.AwaitFixtureFrame(w, func() (ui.AtlasStats, error) { return atlas.MotionFrame(poses(), path) })
		must(e)
		return v
	}
	var cur bridge.Cursor
	if *out != "" {
		must(os.MkdirAll(*out, 0755))
		if *video {
			must(os.MkdirAll(filepath.Join(*out, "frames"), 0755))
		}
	}
	start := time.Now()
	next := start
	nextClip := start
	newStart := false
	var app stall
	finished := false
	var samples []sample
	var probeTimes []time.Time
	var probeFrames []string
	var frameCount int
	var clipTimes []float64
	var probeAt time.Time
	deadline := start.Add(3200 * time.Millisecond)
	for {
		now := time.Now()
		engine.AdvanceTo(now.Sub(start))
		if s, ok := mail.After(cur.Current.Revision); ok {
			oldPhase := cur.Current.Phase
			accepted, fresh := cur.Apply(s)
			if !accepted {
				log.Fatal("cursor rejected mailbox")
			}
			if s.Phase != oldPhase {
				switch s.Phase {
				case bridge.Busy:
					page.Phase.Label = "BLOCKED"
					probeAt = now.Add(160 * time.Millisecond)
				case bridge.Recovered:
					page.Phase.Label = "RECOVERED"
				case bridge.Ready:
					page.Phase.Label = "READY"
				}
				st, e := atlas.PrepareMotionScene(page.Root)
				must(e)
				if st.UploadBytes != 0 {
					log.Fatalf("prewarm missed %d bytes", st.UploadBytes)
				}
			}
			if fresh && s.Playing {
				// Full snapshot triggers one renderer-owned timeline; phase updates don't restart it.
				x.Set(0)
				angle.Set(0)
				var cues []motion.Cue
				for i := 0; i < 8; i++ {
					goal := 0.
					if i%2 == 0 {
						goal = 760
					}
					cues = append(cues, motion.Cue{After: time.Duration(i) * 350 * time.Millisecond, Target: goal, Duration: 350 * time.Millisecond, Ease: motion.EaseInOut})
				}
				x.Timeline(cues...)
				angle.Tween(8*math.Pi, 2800*time.Millisecond, motion.Linear)
			}
		}
		kind, px, py := w.PointerEvent(0)
		if kind == 1 {
			return
		}
		if kind == 4 {
			page.Root.Click(px, py)
		}
		if *out != "" && !newStart && now.Sub(start) > 200*time.Millisecond {
			b := page.Trigger.Bounds
			must(w.InjectPointer(4, b.X+b.W/2, b.Y+b.H/2, func(k int, x, y float64) { page.Root.Click(x, y) }))
			newStart = true
		}
		t := time.Now()
		st := render("")
		ended := time.Now()
		if *out != "" {
			samples = append(samples, sample{ended, x.Value(), cur.Current.Revision, float64(ended.Sub(t)) / float64(time.Millisecond), st.UploadBytes})
			if cur.Current.Phase == bridge.Busy && !now.Before(probeAt) && len(probeTimes) < 5 && *probes && !*video {
				f := filepath.Join(*out, fmt.Sprintf("blocked-%d.png", len(probeTimes)+1))
				render(f)
				probeTimes = append(probeTimes, time.Now())
				probeFrames = append(probeFrames, f)
				probeAt = probeAt.Add(200 * time.Millisecond)
			}
			if *video && !now.Before(nextClip) {
				render(filepath.Join(*out, "frames", fmt.Sprintf("%04d.png", frameCount)))
				clipTimes = append(clipTimes, time.Since(start).Seconds())
				frameCount++
				nextClip = nextClip.Add(time.Second / 15)
				if nextClip.Before(now) {
					nextClip = now.Add(time.Second / 15)
				}
			}
			select {
			case app = <-results:
				finished = true
			default:
			}
			if now.After(deadline) && finished {
				break
			}
			if now.After(start.Add(5 * time.Second)) {
				log.Fatal("application did not recover")
			}
		}
		next = next.Add(time.Second / 120)
		if wait := time.Until(next); wait > 0 {
			time.Sleep(wait)
		} else {
			next = time.Now()
		}
	}
	if renderTID == app.TID || !finished || app.End.Sub(app.Start) < time.Second {
		log.Fatal("thread separation/stall failed")
	}
	var durations, gaps []float64
	var previous time.Time
	var distinct = map[int]bool{}
	bytes := 0
	var busyCount int
	for _, s := range samples {
		if !s.at.Before(app.Start) && s.at.Before(app.End) {
			busyCount++
			distinct[int(s.position)] = true
			durations = append(durations, s.duration)
			bytes += s.upload
			if !previous.IsZero() {
				gaps = append(gaps, float64(s.at.Sub(previous))/float64(time.Millisecond))
			}
			previous = s.at
		}
	}
	minFrames, minDistinct := 60, 30
	if *video {
		minFrames, minDistinct = 25, 15
	}
	if busyCount < minFrames || len(distinct) < minDistinct || bytes != 0 {
		log.Fatalf("render stall: frames=%d poses=%d uploads=%d", busyCount, len(distinct), bytes)
	}
	if *probes {
		if len(probeTimes) < 3 {
			log.Fatal("not enough pixel probes")
		}
		for _, p := range probeTimes {
			if p.Before(app.Start) || p.After(app.End) {
				log.Fatal("pixel probe outside stall")
			}
		}
	}
	backend, device := w.Backend()
	if *blend {
		backend, device = "blend2d", "cpu / SDL software presentation"
	}
	report := map[string]any{"render_tid": renderTID, "app_tid": app.TID, "app_stall_ms": float64(app.End.Sub(app.Start)) / float64(time.Millisecond), "app_work_checksum": app.Work, "frames_during_stall": busyCount, "distinct_positions_during_stall": len(distinct), "render_call_p50_ms": pctl(durations, .5), "inter_frame_p50_ms": pctl(gaps, .5), "inter_frame_p95_ms": pctl(gaps, .95), "max_gap_ms": pctl(gaps, 1), "motion_atlas_upload_bytes": bytes, "probe_files": probeFrames, "probe_count": len(probeFrames), "clip_frames": frameCount, "clip_capture_times_s": clipTimes, "renderer": backend, "device": device}
	data, e := json.MarshalIndent(report, "", "  ")
	must(e)
	must(os.WriteFile(filepath.Join(*out, "isolation.json"), data, 0644))
	fmt.Println(string(data))
}
