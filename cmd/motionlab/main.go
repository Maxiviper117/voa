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

	engine "github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/internal/threadid"
	"github.com/Maxiviper117/voa/ui"
	"github.com/Maxiviper117/voa/unified"
)

func med(v []float64) float64 { sort.Float64s(v); return v[len(v)/2] }
func main() {
	out := flag.String("capture", "", "capture frames and report")
	noCapture := flag.Bool("no-frame-capture", false, "skip PNG capture during the scripted benchmark")
	software := flag.Bool("software", false, "use the SDL software renderer")
	blend := flag.Bool("blend2d", false, "use the experimental Blend2D CPU renderer")
	tiled := flag.Bool("tiled", false, "use experimental retained Blend2D tiles")
	verify := flag.Bool("verify-tiles", false, "compare each tiled frame with full repaint")
	workers := flag.Int("blend2d-workers", 1, "total Blend2D rendering threads")
	mode := flag.String("renderer", "", "select auto (default), cpu or gpu")
	legacyNative := flag.Bool("legacy-native", false, "use the original native SDL geometry renderer for comparison")
	gallery := flag.Bool("gallery", false, "open the motion studies grid")
	flag.Parse()
	if *tiled {
		*blend = true
	}
	if *mode == "" && !*legacyNative && !*software && !*blend && !*verify && *workers == 1 {
		*mode = "auto"
	}
	var w *ui.Window
	var a *ui.AtlasRenderer
	var err error
	if *mode != "" {
		policy, ok := map[string]ui.Renderer{"auto": ui.Auto, "cpu": ui.CPU, "gpu": ui.GPU}[*mode]
		if !ok || *legacyNative || *software || *blend || *verify || *workers != 1 {
			log.Fatal("use -renderer auto|cpu|gpu without legacy backend flags")
		}
		w, a, err = ui.OpenRenderer("Voa / Motion lab", 1160, 780, policy)
	} else {
		w, err = ui.OpenBackend("Voa / Motion lab", 1160, 780, !*software && !*blend)
	}
	if err != nil {
		log.Fatal(err)
	}
	defer w.Close()
	if a == nil {
		a, err = ui.NewAtlasRenderer(w)
	}
	if err != nil {
		log.Fatal(err)
	}
	defer a.Close()
	if *blend {
		var err error
		if *tiled {
			err = a.UseTiledBlend2D(*workers, *verify)
		} else {
			err = a.UseBlend2D(*workers)
		}
		if err != nil {
			log.Fatal(err)
		}
	}
	must := func(e error) {
		if e != nil {
			log.Fatal(e)
		}
	}
	build := newApp
	if *out == "" || *gallery {
		build = newInteractiveApp
	}
	app := startApp(build)
	defer app.close()
	l := &lab{Renderer: unified.NewRenderer(w, a), app: app}
	_, err = l.apply(<-app.replies)
	must(err)
	renderTID := threadid.Current()
	if app.appTID == renderTID {
		log.Fatal("app and renderer share a thread")
	}
	draw := func(path string) ui.AtlasStats {
		st, e := engine.AwaitFixtureFrame(w, func() (ui.AtlasStats, error) { return l.Present(path) })
		must(e)
		return st
	}
	draw("")
	if *gallery {
		x, y, ok := l.Displayed.Point(0, more)
		if !ok {
			log.Fatal("missing gallery button")
		}
		must(l.inject(4, x, y))
		draw("")
		if *out != "" {
			must(os.MkdirAll(*out, 0755))
			for i, at := range []int{180, 450, 900, 3000} {
				l.Advance(time.Duration(at) * time.Millisecond)
				draw(filepath.Join(*out, fmt.Sprintf("gallery-%d.png", i)))
			}
			for _, sample := range studies {
				x, y, ok := l.Displayed.Point(0, sample.title)
				if !ok {
					log.Fatal(sample.title)
				}
				must(l.inject(4, x, y))
				draw("")
			}
			x, y, ok = l.Displayed.Point(0, back)
			if !ok {
				log.Fatal("missing back")
			}
			must(l.inject(4, x, y))
			draw(filepath.Join(*out, "basics.png"))
			return
		}
	}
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
			pos[i] = l.Window.Metrics().LogicalRect(l.Tree.Nodes[key].Bounds).X + x.Value()
		}
		return pos
	}
	var times, prepare, rasterQueue, rasterEnd, upload, sdlDraw, sdlFlush, present []float64
	var tileDamage, tileReplay, tileJoin, tileCopy []float64
	bytes, presentBytes, dirtyPixels, dirtyTiles, directRects, fullRepaints := 0, 0, 0, 0, 0, 0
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
			b := l.Window.Metrics().LogicalRect(l.Tree.Nodes[dragKey].Bounds)
			must(l.inject(2, b.X+30, b.Y+20))
		case 162, 169, 176:
			b := l.Window.Metrics().LogicalRect(l.Tree.Nodes[dragKey].Bounds)
			must(l.inject(3, b.X+30+float64(i-155)*9, b.Y+20))
		case 181:
			b := l.Window.Metrics().LogicalRect(l.Tree.Nodes[dragKey].Bounds)
			must(l.inject(4, b.X+30+190, b.Y+20))
		}

		start := time.Now()
		st := draw("")
		elapsed := float64(time.Since(start)) / float64(time.Millisecond)
		if i >= 8 {
			times = append(times, elapsed)
			prepare = append(prepare, float64(st.Prepare)/float64(time.Microsecond))
			rasterQueue = append(rasterQueue, float64(st.RasterQueue)/float64(time.Millisecond))
			tileDamage = append(tileDamage, float64(st.TileDamage)/float64(time.Millisecond))
			tileReplay = append(tileReplay, float64(st.TileReplay)/float64(time.Millisecond))
			tileJoin = append(tileJoin, float64(st.TileJoin)/float64(time.Millisecond))
			tileCopy = append(tileCopy, float64(st.TileCopy)/float64(time.Millisecond))
			rasterEnd = append(rasterEnd, float64(st.RasterEnd)/float64(time.Millisecond))
			upload = append(upload, float64(st.TextureUpload)/float64(time.Millisecond))
			sdlDraw = append(sdlDraw, float64(st.SDLDraw)/float64(time.Millisecond))
			sdlFlush = append(sdlFlush, float64(st.SDLFlush)/float64(time.Millisecond))
			present = append(present, float64(st.Present)/float64(time.Millisecond))
			bytes += st.UploadBytes
			presentBytes += st.PresentationBytes
			dirtyPixels += st.DirtyPixels
			dirtyTiles += st.DirtyTiles
			directRects += st.DirectRects
			fullRepaints += st.FullRepaint
			geometry = max(geometry, st.GeometryCalls)
		}
		if !*noCapture && i%4 == 0 {
			draw(filepath.Join(*out, "frames", fmt.Sprintf("%04d.png", frames)))
			frames++
		}
		if !*noCapture && i == 175 {
			draw(filepath.Join(*out, "motion-lab.png"))
		}
	}
	if bytes != 0 || l.Reused != len(l.Tree.Rows) || l.Current.Revision != 2 || !interruption || !flipChecked || drag.Value() != 280 || spring.Value() != 0 || l.Engine.Active() {
		log.Fatalf("motion end mismatch: bytes=%d revision=%d drag=%v spring=%v active=%v", bytes, l.Current.Revision, drag.Value(), spring.Value(), l.Engine.Active())
	}
	backend, device := w.Backend()
	if *mode != "" && a.AdaptiveCPU() && !a.OwnCPU() {
		*blend = true
		*tiled = true
	}
	if a.OwnCPU() {
		*tiled = true
		backend, device = "voa-cpu", "Voa raster / SDL software presentation"
	} else if *blend {
		backend, device = "blend2d", "cpu / SDL software presentation"
	}
	report := map[string]any{
		"renderer":                                 backend,
		"device":                                   device,
		"display_hz":                               w.RefreshRate(),
		"simulation_hz":                            120,
		"video_fps":                                30,
		"timed_frames":                             len(times),
		"motion_prepare_median_us":                 med(prepare),
		"motion_frame_median_ms":                   med(times),
		"present_median_ms":                        med(present),
		"frame_captures_enabled":                   !*noCapture,
		"motion_frame_p95_ms":                      times[int(.95*float64(len(times)-1))],
		"motion_frame_atlas_upload_bytes":          bytes,
		"motion_frame_cpu_presentation_bytes":      presentBytes,
		"dirty_pixels_total":                       dirtyPixels,
		"dirty_tiles_total":                        dirtyTiles,
		"direct_rects_total":                       directRects,
		"full_repaints_total":                      fullRepaints,
		"tiled":                                    *tiled,
		"verify_tiles":                             *verify,
		"scene_builds":                             app.builds,
		"scene_revisions":                          l.Current.Revision,
		"retained_layers":                          l.Reused,
		"app_tid":                                  app.appTID,
		"render_tid":                               renderTID,
		"geometry_calls_per_frame":                 geometry,
		"initial_and_layout_atlas_upload_bytes":    l.PreparationBytes(),
		"initial_and_layout_cpu_atlas_bytes":       l.CPUAtlasBytes(),
		"retarget_preserved_position_and_velocity": interruption,
		"flip_no_jump":                             flipChecked,
		"pointer_snap":                             drag.Value(),
	}
	if *blend {
		stages := map[string][]float64{"raster_queue": rasterQueue, "raster_context_end": rasterEnd,
			"texture_upload": upload, "sdl_draw_queue": sdlDraw, "sdl_flush": sdlFlush, "present": present}
		if *tiled {
			stages["tile_damage"] = tileDamage
			stages["tile_replay"] = tileReplay
			stages["tile_join"] = tileJoin
			stages["tile_copy"] = tileCopy
		}
		for name, samples := range stages {
			report[name+"_median_ms"] = med(samples)
			report[name+"_p95_ms"] = samples[int(.95*float64(len(samples)-1))]
		}
	}
	b, e := json.MarshalIndent(report, "", "  ")
	must(e)
	must(os.WriteFile(filepath.Join(*out, "motion-benchmark.json"), b, 0644))
	fmt.Println(string(b))
}
