// tilebench measures retained damage through the native scene renderer.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"runtime"
	"sort"
	"time"

	"github.com/Maxiviper117/voa/internal/platform"
	"github.com/Maxiviper117/voa/internal/scene"
)

type result struct {
	Scenario      string  `json:"scenario"`
	MedianMS      float64 `json:"median_ms"`
	P95MS         float64 `json:"p95_ms"`
	DirtyFraction float64 `json:"dirty_fraction"`
	UploadBytes   int     `json:"upload_bytes"`
	DirectRects   int     `json:"direct_rects"`
	FullRepaints  int     `json:"full_repaints"`
	Samples       int     `json:"samples"`
}

func main() {
	mode := flag.String("mode", "tiled", "tiled or full")
	verify := flag.Bool("verify", false, "check tiled pixels against full repaint")
	samples := flag.Int("samples", 100, "timed frames per scenario")
	flag.Parse()
	if *mode != "tiled" && *mode != "full" || *samples < 1 {
		log.Fatal("invalid options")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w, err := platform.OpenBackend("damage benchmark", 1160, 780, false)
	if err != nil {
		log.Fatal(err)
	}
	defer w.Close()
	results := []result{}
	for _, name := range []string{"idle", "caret", "damage-64", "damage-128", "damage-256", "damage-512", "damage-768", "full-damage", "scroll", "resize"} {
		a, e := platform.NewAtlasRenderer(w)
		if e != nil {
			log.Fatal(e)
		}
		if *mode == "tiled" {
			e = a.UseTiledBlend2D(1, *verify)
		} else {
			e = a.UseBlend2D(1)
		}
		if e != nil {
			log.Fatal(e)
		}
		label := scene.Text("Text and UI", "text-xl text-zinc-950")
		label.Absolute = &scene.Rect{X: 20, Y: 20, W: 240, H: 40}
		moving := scene.Box("")
		moving.Style.BG = 0xe84017
		size := 64
		switch name {
		case "caret":
			size = 2
		case "damage-128":
			size = 128
		case "damage-256":
			size = 256
		case "damage-512":
			size = 512
		case "damage-768":
			size = 768
		case "full-damage":
			size = 1160
		}
		height := min(size, 780)
		if name == "caret" {
			height = 20
		}
		moving.Absolute = &scene.Rect{X: 0, Y: 0, W: float64(size), H: float64(height)}
		if name == "scroll" {
			moving = scene.Box("")
			moving.Absolute = &scene.Rect{X: 0, Y: 0, W: 1160, H: 780}
			for i := 0; i < 30; i++ {
				row := scene.Text(fmt.Sprintf("Row %04d  scroll sample", i), "text-xl text-zinc-950")
				row.Absolute = &scene.Rect{X: 30, Y: float64(i * 25), W: 500, H: 24}
				moving.Children = append(moving.Children, row)
			}
		}
		root := scene.Box("bg-white", label, moving)
		if _, e = a.PrepareMotionScene(root); e != nil {
			log.Fatal(e)
		}
		times := make([]float64, 0, *samples)
		dirty, bytes, direct, full := 0, 0, 0, 0
		count := *samples
		if name == "resize" {
			count = min(10, *samples)
		}
		for i := -10; i < count; i++ {
			start := time.Now()
			if name == "resize" && i >= 0 {
				width := 1160 + i%2
				if e = a.RecreateDrawable(width, 780); e != nil {
					log.Fatal(e)
				}
				if _, e = a.PrepareMotionScene(root); e != nil {
					log.Fatal(e)
				}
			}
			pose := platform.LayerPose{Node: moving, Scale: 1, Opacity: 1}
			if name != "idle" && name != "resize" {
				pose.X = float64(i & 1)
			}
			if name == "caret" {
				pose.X = 50
				pose.Opacity = float64(i & 1)
			}
			if name == "scroll" {
				pose.X = 0
				pose.Y = float64((i & 1) * -8)
			}
			st, e := a.MotionFrame([]platform.LayerPose{pose}, "")
			if e != nil {
				log.Fatal(e)
			}
			if i >= 0 {
				times = append(times, float64(time.Since(start))/float64(time.Millisecond))
				dirty += st.DirtyPixels
				bytes += st.PresentationBytes
				direct += st.DirectRects
				full += st.FullRepaint
			}
		}
		sort.Float64s(times)
		results = append(results, result{name, times[len(times)/2], times[int(math.Floor(.95*float64(len(times)-1)))], float64(dirty) / float64(count*1160*780), bytes, direct, full, count})
		a.Close()
	}
	out := struct {
		Mode    string   `json:"mode"`
		Direct  string   `json:"direct_setting"`
		Results []result `json:"results"`
	}{*mode, os.Getenv("VOA_TILE_DIRECT"), results}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err = enc.Encode(out); err != nil {
		log.Fatal(err)
	}
}
