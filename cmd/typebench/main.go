package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/Maxiviper117/voa/demo/pages"
	engine "github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/ui"
	"log"
	"os"
	"path/filepath"
	"sort"
	"time"
)

func med(v []float64) float64 { sort.Float64s(v); return v[len(v)/2] }
func main() {
	out := flag.String("capture", "", "capture directory; exercise renderer and exit")
	projects := flag.Bool("projects", false, "open black and white projects demo")
	flag.Parse()
	w, e := ui.OpenBackend("Voa - Atlas playground", 1160, 780, true)
	if e != nil {
		log.Fatal(e)
	}
	defer w.Close()
	atlas, e := ui.NewAtlasRenderer(w)
	if e != nil {
		log.Fatal(e)
	}
	defer atlas.Close()
	must := func(e error) {
		if e != nil {
			log.Fatal(e)
		}
	}
	frame := func(root *ui.Node, layout bool, path string) ui.AtlasStats {
		s, e := engine.AwaitFixtureFrame(w, func() (ui.AtlasStats, error) { return atlas.Frame(root, layout, path) })
		must(e)
		return s
	}
	if *projects && *out == "" {
		s := ui.NewRuntime().Scope()
		root, _ := pages.Projects(s)
		defer s.Dispose()
		frame(root, true, "")
		for {
			kind, changed := w.Event(root, 100)
			if kind == 1 {
				return
			}
			if changed {
				frame(root, true, "")
			}
		}
	}
	s := ui.NewRuntime().Scope()
	root, txt := pages.Typography(s)
	defer s.Dispose()
	cold := frame(root, true, "")
	if *out == "" {
		for {
			kind, changed := w.Event(root, 100)
			if kind == 1 {
				return
			}
			if changed {
				frame(root, false, "")
			}
		}
	}
	must(os.MkdirAll(*out, 0755))
	must(w.ClickEvent(root, "Change sample"))
	warm := frame(root, false, filepath.Join(*out, "glyph-playground.png"))
	if warm.UploadBytes != 0 || txt.Peek() != "9876543210" {
		log.Fatalf("warm sample did not reuse: %+v", warm)
	}
	must(w.ClickEvent(root, "Recolor"))
	recolor := frame(root, false, "")
	if recolor.UploadBytes != 0 || recolor.NewIcons != 0 {
		log.Fatal("tint uploaded a mask")
	}
	// A new codepoint in the same mono size creates one mask, then is reused.
	txt.Set("Ω876543210")
	miss := frame(root, false, "")
	if miss.NewGlyphs != 1 || miss.UploadBytes <= 0 {
		log.Fatalf("unexpected cold glyph: %+v", miss)
	}
	txt.Set("9876543210")
	frame(root, false, "")
	txt.Set("Ω876543210")
	hit := frame(root, false, "")
	if hit.UploadBytes != 0 {
		log.Fatal("warm glyph reuploaded")
	}
	txt.Set("0123456789")
	frame(root, false, "")
	lig, e := atlas.GlyphCount("office", 32)
	must(e)
	if lig >= 6 {
		log.Fatalf("ligature not shaped: %d", lig)
	}
	var timesCPU, timesAtlas []float64
	sumAtlas := 0
	maxCalls := 0
	for i := 0; i < 220; i++ {
		if i%2 == 0 {
			txt.Set("9876543210")
		} else {
			txt.Set("0123456789")
		}
		begin := time.Now()
		stats := frame(root, false, "")
		elapsed := float64(time.Since(begin)) / float64(time.Millisecond)
		if i >= 20 {
			timesAtlas = append(timesAtlas, elapsed)
			sumAtlas += stats.UploadBytes
			maxCalls = max(maxCalls, stats.GeometryCalls)
		}
	}
	for i := 0; i < 220; i++ {
		if i%2 == 0 {
			txt.Set("9876543210")
		} else {
			txt.Set("0123456789")
		}
		begin := time.Now()
		must(w.Present(root, ""))
		elapsed := float64(time.Since(begin)) / float64(time.Millisecond)
		if i >= 20 {
			timesCPU = append(timesCPU, elapsed)
		}
	}
	if sumAtlas != 0 {
		log.Fatal("warm frames uploaded masks")
	}
	count, runs := atlas.Counts()
	backend, device := w.Backend()
	ps := ui.NewRuntime().Scope()
	p, view := pages.Projects(ps)
	defer ps.Dispose()
	proj := frame(p, true, filepath.Join(*out, "projects-monochrome.png"))
	must(w.ClickEvent(p, "Active view"))
	frame(p, true, "")
	if view.Peek() != "Active view" {
		log.Fatal("projects state event failed")
	}
	must(w.ClickEvent(p, "All projects"))
	frame(p, true, "")
	must(atlas.ValidateAtlas())
	report := map[string]any{"renderer": backend, "device": device, "cold": cold, "warm_change": warm, "recolor": recolor, "new_glyph": miss, "glyph_replay": hit, "office_glyphs": lig, "atlas_entries_before_projects": count, "shaped_runs_before_projects": runs, "frames": 200, "warm_texture_bytes_total": sumAtlas, "geometry_calls_per_frame": maxCalls, "atlas_median_ms": med(timesAtlas), "cpu_full_median_ms": med(timesCPU), "cpu_full_texture_bytes": 1160 * 780 * 4, "projects_cold": proj}
	b, e := json.MarshalIndent(report, "", "  ")
	must(e)
	must(os.WriteFile(filepath.Join(*out, "atlas-benchmark.json"), b, 0644))
	fmt.Println(string(b))
}
