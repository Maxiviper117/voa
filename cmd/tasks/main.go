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

type sample struct {
	State, Layout, Paint, Upload, Present, Total float64
	Bytes, Nodes                                 int
}

func millis(d time.Duration) float64       { return float64(d) / float64(time.Millisecond) }
func quant(v []float64, p float64) float64 { sort.Float64s(v); return v[int(float64(len(v)-1)*p)] }
func summarize(samples []sample) map[string]any {
	out := map[string]any{"frames": len(samples), "bytes_per_frame": samples[0].Bytes, "paint_nodes": samples[0].Nodes}
	fields := map[string]func(sample) float64{"state": func(s sample) float64 { return s.State }, "layout": func(s sample) float64 { return s.Layout }, "paint": func(s sample) float64 { return s.Paint }, "upload": func(s sample) float64 { return s.Upload }, "present": func(s sample) float64 { return s.Present }, "total": func(s sample) float64 { return s.Total }}
	for k, f := range fields {
		var values []float64
		for _, s := range samples {
			values = append(values, f(s))
		}
		out[k+"_p50_ms"] = quant(values, .5)
		out[k+"_p95_ms"] = quant(values, .95)
	}
	return out
}
func main() {
	mode := flag.String("backend", "software", "software or accelerated")
	report := flag.String("report", "", "artifact directory with benchmarks and screenshot")
	flag.Parse()
	b := ui.NewBoard(1000)
	defer b.Close()
	w, err := ui.OpenBackend("Voa - Task workspace", 1160, 820, *mode == "accelerated")
	if err != nil {
		log.Fatal(err)
	}
	defer w.Close()
	die := func(err error) {
		if err != nil {
			log.Fatal(err)
		}
	}
	frame := func(full bool, nodes []*ui.Node, shot string) ui.FrameStats {
		stats, err := w.Frame(b.Root, full, nodes, shot)
		die(err)
		return stats
	}
	paint := func(shot string) { full, nodes := b.Damage(); frame(full, nodes, shot) }
	paint("")
	if *report == "" {
		for {
			kind, changed := w.BoardEvent(b, 100)
			if kind == 1 {
				return
			}
			if changed {
				paint("")
			}
		}
	}
	die(os.MkdirAll(*report, 0755))
	name, gl := w.Backend()
	// Native SDL events exercise focus, editable text, filter and keyboard navigation.
	stable := make(map[int]*ui.Node, 1000)
	for id, row := range b.Rows {
		stable[id] = row.Node
	}
	row := b.Rows[3]
	die(w.InjectBoard(b, row.Input, "", 0))
	paint("")
	old := row.Title.Peek()
	updates := b.Updates
	die(w.InjectBoard(b, nil, " [edited]", 0))
	full, nodes := b.Damage()
	if full || len(nodes) != 1 || nodes[0] != row.Node || b.Updates-updates != 1 || b.Focus != 3 || row.Title.Peek() != old+" [edited]" {
		log.Fatal("edit was not isolated")
	}
	frame(false, nodes, filepath.Join(*report, *mode+"-dirty.png"))
	frame(true, nil, filepath.Join(*report, *mode+"-reference.png"))
	for id, n := range stable {
		if b.Rows[id].Node != n {
			log.Fatal("row rebuilt", id)
		}
	}
	die(w.InjectBoard(b, nil, "", 1073741904))
	paint("")
	caret := row.Input.Caret
	b.Move(3, 5)
	paint("")
	if b.Focus != 3 || b.Rows[3].Node != stable[3] || row.Input.Caret != caret {
		log.Fatal("focus after reorder")
	}
	b.Filter(true)
	paint("")
	if b.Focus != 3 || row.Input.Caret != caret {
		log.Fatal("focus or caret after filter")
	}
	die(w.InjectBoard(b, nil, "", 9))
	paint("")
	if b.Focus == 3 {
		log.Fatal("tab did not advance")
	}
	b.Filter(false)
	b.Move(3, 2)
	b.SetFocus(3)
	paint("")
	die(w.InjectBoard(b, nil, "", 8))
	paint("")
	if row.Title.Peek() != old+" [edited" {
		log.Fatal("backspace failed")
	}
	row.Title.Set(old + " [edited]")
	paint("")
	// Same viewport and edit sequence for both modes. No screenshot in timed loop.
	reports := map[string]any{"renderer": name, "graphics_device": gl, "retained_rows": b.Built, "visible_rows": len(b.Visible), "isolated_edit_nodes": 1, "native_input_and_focus": "pass"}
	for _, fullFrame := range []bool{true, false} {
		var samples []sample
		for i := 0; i < 220; i++ {
			start := time.Now()
			if i%2 == 0 {
				row.Title.Set(old + " [edited]x")
			} else {
				row.Title.Set(old + " [edited]")
			}
			st := time.Since(start)
			structural, dirty := b.Damage()
			if structural || len(dirty) != 1 {
				log.Fatal("unexpected damage")
			}
			fs := frame(fullFrame, dirty, "")
			total := time.Since(start)
			if i >= 20 {
				samples = append(samples, sample{millis(st), millis(fs.Layout), millis(fs.Paint), millis(fs.Upload), millis(fs.Present), millis(total), fs.Bytes, fs.Nodes})
			}
		}
		key := "partial"
		if fullFrame {
			key = "full"
		}
		reports[key] = summarize(samples)
	}
	// Removal leaves no live subscriptions.
	b.Remove(1000)
	paint("")
	if b.Rows[1000] != nil {
		log.Fatal("remove failed")
	}
	output, err := json.MarshalIndent(reports, "", "  ")
	die(err)
	die(os.WriteFile(filepath.Join(*report, *mode+".json"), output, 0644))
	fmt.Println(string(output))
}
