package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"

	"github.com/Maxiviper117/voa/internal/threadid"
	"github.com/Maxiviper117/voa/ui"
	"github.com/Maxiviper117/voa/unified"
)

func med(v []float64) float64 { sort.Float64s(v); return v[len(v)/2] }
func main() {
	out := flag.String("capture", "", "capture frames and report")
	software := flag.Bool("software", false, "request SDL software presentation")
	flag.Parse()
	w, err := ui.OpenBackend("Voa / Motion lab", 1160, 780, !*software)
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
	app := startApp(newApp)
	defer app.close()
	l := &lab{Renderer: unified.NewRenderer(w, a), app: app}
	_, err = l.apply(<-app.replies)
	must(err)
	renderTID := threadid.Current()
	if app.appTID == renderTID {
		log.Fatal("app and renderer share a thread")
	}
	draw := func(path string) ui.AtlasStats { st, e := l.Present(path); must(e); return st }
	draw("")
	if *out == "" {
		must(l.run())
		return
	}
	must(os.MkdirAll(filepath.Join(*out, "frames"), 0755))
	click := func(name string) {
		x, y, ok := l.Displayed.Point(0, name)
		if !ok {
			log.Fatal(name)
		}
		must(l.inject(4, x, y))
	}
	spring := l.Layer(springKey).X
	drag := l.Layer(dragKey).X
	tilePositions := func() [3]float64 {
		var pos [3]float64
		for i := range pos {
			key := tileKey(i)
			x := l.Layer(key).X
			pos[i] = l.Tree.Nodes[key].Bounds.X + x.Value()
		}
		return pos
	}
	var times, prepare, raster []float64
	bytes := 0
	frameBytes := 0
	frames := 0
	geometry := 0
	var interruption bool
	var flipChecked bool
	for i := 0; i < 480; i++ {
		at := time.Duration(i) * time.Second / 120
		l.Advance(at)
		switch i {
		case 8:
			click("Retarget spring")
			click("Play sequence")
		case 29:
			x, v := spring.Value(), spring.Velocity()
			click("Retarget spring")
			interruption = x == spring.Value() && v == spring.Velocity() && v > 0
			if !interruption {
				log.Fatal("spring discontinuity")
			}
		case 85:
			previous := tilePositions()
			order := slices.Clone(l.Tree.Rows)
			click(reorder)
			if !slices.Equal(order, l.Tree.Rows) {
				log.Fatal("card paint order changed during FLIP")
			}
			flipChecked = true
			for i, x := range tilePositions() {
				if math.Abs(x-previous[i]) > .001 {
					log.Fatal("FLIP jump")
				}
			}
		case 155:
			b := l.Tree.Nodes[dragKey].Bounds
			must(l.inject(2, b.X+30, b.Y+20))
		case 162, 169, 176:
			b := l.Tree.Nodes[dragKey].Bounds
			must(l.inject(3, b.X+30+float64(i-155)*9, b.Y+20))
		case 181:
			b := l.Tree.Nodes[dragKey].Bounds
			must(l.inject(4, b.X+30+190, b.Y+20))
		}

		start := time.Now()
		st := draw("")
		elapsed := float64(time.Since(start)) / float64(time.Millisecond)
		if i >= 8 {
			times = append(times, elapsed)
			prepare = append(prepare, float64(st.Prepare)/float64(time.Microsecond))
			raster = append(raster, float64(st.Raster)/float64(time.Millisecond))
			bytes += st.UploadBytes
			frameBytes += st.FrameUploadBytes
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
	if bytes != 0 || l.Reused != len(l.Tree.Rows) || l.Current.Revision != 2 || !interruption || !flipChecked || drag.Value() != 280 || spring.Value() != 0 || l.Engine.Active() {
		log.Fatalf("motion end mismatch: bytes=%d revision=%d drag=%v spring=%v active=%v", bytes, l.Current.Revision, drag.Value(), spring.Value(), l.Engine.Active())
	}
	backend, device := w.Backend()
	report := map[string]any{
		"renderer":                              backend,
		"motion_rasterizer":                     a.Rasterizer(),
		"device":                                device,
		"display_hz":                            w.RefreshRate(),
		"simulation_hz":                         120,
		"video_fps":                             30,
		"timed_frames":                          len(times),
		"motion_prepare_median_us":              med(prepare),
		"motion_prepare_p95_us":                 prepare[int(.95*float64(len(prepare)-1))],
		"motion_frame_median_ms":                med(times),
		"motion_frame_p95_ms":                   times[int(.95*float64(len(times)-1))],
		"motion_frame_atlas_upload_bytes":       bytes,
		"scene_builds":                          app.builds,
		"scene_revisions":                       l.Current.Revision,
		"retained_layers":                       l.Reused,
		"app_tid":                               app.appTID,
		"render_tid":                            renderTID,
		"geometry_calls_per_frame":              geometry,
		"initial_and_layout_atlas_upload_bytes": l.PreparationBytes(),
		"retarget_preserved_position_and_velocity": interruption,
		"flip_no_jump": flipChecked,
		"pointer_snap": drag.Value(),
	}
	if slices.Max(raster) > 0 {
		report["pixman_frame_upload_bytes"] = frameBytes
		report["motion_raster_median_ms"] = med(raster)
		report["motion_raster_p95_ms"] = raster[int(.95*float64(len(raster)-1))]
	}
	b, e := json.MarshalIndent(report, "", "  ")
	must(e)
	must(os.WriteFile(filepath.Join(*out, "motion-benchmark.json"), b, 0644))
	fmt.Println(string(b))
}
