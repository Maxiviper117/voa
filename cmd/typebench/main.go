package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/Maxiviper117/voa/ui"
	"log"
	"os"
	"path/filepath"
	"sort"
	"time"
)

func makeTypePage() (*ui.Node, *ui.Scope, *ui.Signal[string], *ui.Node) {
	rt := ui.NewRuntime()
	s := rt.Scope()
	text := s.State("0123456789")
	dynamic := s.LiveText(text, "text-4xl font-mono text-white")
	accent := ui.Icon("lucide/zap", "w-8 h-8 text-indigo-300")
	icon := func(name, label, col string) *ui.Node {
		return ui.Box("flex-1 h-24 rounded-xl border border-slate-700 p-3 items-center gap-2", ui.Icon(name, "w-8 h-8 "+col), ui.Text(label, "text-xs font-mono text-slate-400"))
	}
	root := ui.Box("bg-slate-950 p-8 gap-5",
		ui.Box("flex-row justify-between items-center h-16", ui.Box("gap-1", ui.Text("Typography lab", "text-3xl font-semibold"), ui.Text("HarfBuzz shaping / reusable glyph and SVG masks", "text-sm text-slate-400")), ui.Box("flex-row gap-2 items-center", ui.Icon("lucide/zap", "w-6 h-6 text-indigo-300"), ui.Text("ATLAS RENDERER", "text-xs font-mono text-indigo-300"))),
		ui.Box("flex-row gap-4 h-52",
			ui.Box("flex-1 bg-slate-900 rounded-2xl border border-slate-800 p-6 gap-3", ui.Text("TYPE SPECIMEN", "text-xs font-semibold text-slate-400"), ui.Text("Aa  office", "text-5xl font-semibold"), ui.Text("Affinity & efficiency", "text-2xl text-slate-300"), ui.Text("Small labels stay crisp at 14px.", "text-sm text-slate-400")),
			ui.Box("flex-1 bg-slate-900 rounded-2xl border border-slate-800 p-6 gap-3", ui.Text("SCRIPT AND SYMBOLS", "text-xs font-semibold text-slate-400"), ui.Text("Olá, café — ação", "text-2xl"), ui.Text("Γειά σου  Ωμέγα", "text-2xl text-indigo-300"), ui.Text("مرحبا بالعالم", "text-2xl"), ui.Text("Single-font shaping; fallback is future work.", "text-xs text-slate-400"))),
		ui.Box("bg-slate-900 rounded-2xl border border-slate-800 p-5 gap-3 h-44", ui.Box("flex-row justify-between items-center", ui.Text("LIVE GLYPH CACHE", "text-xs font-semibold text-slate-400"), ui.Button("Change sample", "h-9 w-36 bg-indigo-600 rounded-lg text-sm font-semibold", func() {
			if text.Peek() == "0123456789" {
				text.Set("9876543210")
			} else {
				text.Set("0123456789")
			}
		})), dynamic, ui.Text("Reorder the same digits: no new glyph masks need uploading.", "text-sm text-slate-400")),
		ui.Box("gap-3", ui.Box("flex-row justify-between items-center h-8", ui.Text("SVG icon packs", "text-xl font-semibold"), ui.Text("Same mask, different tint", "text-sm text-slate-400")),
			ui.Box("flex-row gap-3 h-24", icon("lucide/search", "Lucide / Search", "text-slate-100"), icon("lucide/zap", "Lucide / Zap", "text-indigo-300"), icon("heroicons/check", "Heroicons / Check", "text-emerald-300"), icon("heroicons/folder", "Heroicons / Folder", "text-slate-100"), ui.Box("flex-1 border border-slate-700 rounded-xl p-3 items-center gap-1", accent, ui.Button("Recolor", "h-8 w-24 bg-slate-800 rounded-lg text-xs", func() {
				if accent.Style.FG == ui.Color(0xa5b4fc) {
					accent.Style.FG = ui.Color(0x34d399)
				} else {
					accent.Style.FG = ui.Color(0xa5b4fc)
				}
			})))))
	return root, s, text, accent
}
func makeProjects() (*ui.Node, *ui.Scope, *ui.Signal[string]) {
	rt := ui.NewRuntime()
	s := rt.Scope()
	view := s.State("All projects")
	tag := func(t string) *ui.Node {
		return ui.Box("w-28 items-center bg-zinc-100 border border-zinc-200 rounded-md px-3 py-1", ui.Text(t, "text-xs font-semibold text-zinc-700"))
	}
	nav := func(name string) *ui.Node {
		return ui.Box("h-9 px-3 flex-row gap-3 items-center", ui.Icon("heroicons/folder", "w-5 h-5 text-zinc-500"), ui.Text(name, "text-sm text-zinc-700"))
	}
	side := ui.Box("w-56 bg-zinc-50 border border-zinc-200 p-5 gap-4",
		ui.Box("flex-row gap-3 h-12 items-center", ui.Box("w-9 h-9 bg-zinc-950 rounded-lg items-center justify-center", ui.Icon("lucide/zap", "w-5 h-5 text-white")), ui.Box("gap-1", ui.Text("Studio", "font-semibold text-zinc-950"), ui.Text("Personal workspace", "text-xs text-zinc-500"))),
		ui.Text("WORKSPACE", "text-xs font-semibold text-zinc-500"),
		ui.Box("bg-zinc-200 rounded-md p-3 h-10", ui.Text("Projects", "text-sm font-semibold text-zinc-950")), nav("Activity"), nav("Settings"), ui.Box("flex-1"), ui.Box("border border-zinc-200 rounded-lg bg-white p-3 gap-1", ui.Text("Local workspace", "text-sm font-semibold text-zinc-950"), ui.Text("Native Go / Linux", "text-xs text-zinc-500")))
	metric := func(title, value, desc string) *ui.Node {
		return ui.Box("flex-1 bg-white border border-zinc-200 rounded-xl p-5 gap-2", ui.Text(title, "text-sm font-semibold text-zinc-700"), ui.Text(value, "text-3xl font-semibold text-zinc-950"), ui.Text(desc, "text-xs text-zinc-500"))
	}
	row := func(name, sub, owner, status string) *ui.Node {
		return ui.Box("flex-row items-center px-4 gap-3 h-16 border border-zinc-200 rounded-md bg-white", ui.Box("w-9 h-9 bg-zinc-100 rounded-md items-center justify-center", ui.Icon("heroicons/folder", "w-5 h-5 text-zinc-700")), ui.Box("flex-1 gap-1", ui.Text(name, "text-sm font-semibold text-zinc-950"), ui.Text(sub, "text-xs text-zinc-500")), ui.Text(owner, "w-28 text-sm text-zinc-600"), tag(status))
	}
	body := ui.Box("flex-1 bg-white p-8 gap-5",
		ui.Box("flex-row items-center justify-between h-16", ui.Box("gap-1", ui.Text("Projects", "text-3xl font-semibold text-zinc-950"), ui.Text("Manage your work and track progress across projects.", "text-sm text-zinc-500")), ui.Button("+ New project", "w-36 h-10 bg-zinc-950 text-white rounded-md text-sm font-semibold", func() { view.Set("New project requested") })),
		ui.Box("flex-row gap-4 h-32", metric("Total projects", "12", "Across your workspace"), metric("In progress", "5", "Active this week"), metric("Completed", "7", "Ready for review")),
		ui.Box("flex-row items-center justify-between h-12", ui.Box("flex-row gap-3 h-10 items-center", ui.Button("All projects", "h-9 w-28 bg-zinc-950 text-white rounded-md text-sm", func() { view.Set("All projects") }), ui.Button("Active view", "h-9 w-28 border border-zinc-200 bg-white text-zinc-950 rounded-md text-sm", func() { view.Set("Active view") })), ui.Box("border border-zinc-200 rounded-md flex-row gap-2 h-9 px-3 items-center", ui.Icon("lucide/search", "w-4 h-4 text-zinc-500"), ui.Text("Find projects", "w-40 text-sm text-zinc-500"))),
		ui.Box("bg-white rounded-xl border border-zinc-200 p-4 gap-2",
			ui.Box("flex-row items-center justify-between h-10", s.LiveText(view, "text-lg font-semibold text-zinc-950"), ui.Text("PROJECT DIRECTORY", "text-xs font-mono text-zinc-500")),
			row("Voa", "Native UI framework", "Alex", "In progress"), row("Render engine", "Retained display list", "Alex", "In progress"), row("UI primitives", "Utility-first styling", "Design", "Review"), row("Text engine", "Glyph atlas and shaping", "Engineering", "Done")),
		ui.Box("flex-row items-center justify-between h-10", ui.Text("Showing 4 of 12 projects", "text-xs text-zinc-500"), ui.Box("flex-row gap-2 items-center", ui.Icon("heroicons/check", "w-4 h-4 text-zinc-700"), ui.Text("Native / no webview", "text-xs text-zinc-500"))))
	return ui.Box("flex-row bg-white", side, body), s, view
}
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
		s, e := atlas.Frame(root, layout, path)
		must(e)
		return s
	}
	if *projects && *out == "" {
		root, s, _ := makeProjects()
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
	root, s, txt, _ := makeTypePage()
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
	p, ps, view := makeProjects()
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
