package fixtures

import (
	"encoding/json"
	"flag"
	"fmt"
	engine "github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/internal/threadid"
	"github.com/Maxiviper117/voa/ui"
	"github.com/Maxiviper117/voa/unified"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

type cmd struct {
	kind  string
	index int
}
type ack struct {
	Accepted           bool
	Reason             string
	Revision           uint64
	Focus              int
	Epoch3, FocusToken uint64
	Title3, Title4     string
	Done3, Done4       bool
	AppTID             int
}

func appLoop(mail *unified.Mailbox, events <-chan unified.Event, controls <-chan cmd, acks chan<- ack, stop <-chan struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	a := newSceneDriver(mail)
	defer a.Close()
	emit := func(accepted bool, reason string) {
		acks <- ack{accepted, reason, a.Revision, a.Board.Focus, a.Epoch[3], a.FocusToken, a.Board.Rows[3].Title.Peek(), a.Board.Rows[4].Title.Peek(), a.Board.Rows[3].Done.Peek(), a.Board.Rows[4].Done.Peek(), threadid.Current()}
	}
	if e := a.Publish(); e != nil {
		panic(e)
	}
	emit(true, "init")
	for {
		select {
		case <-stop:
			return
		case e := <-events:
			ok, reason := a.Handle(e)
			emit(ok, reason)
		case c := <-controls:
			switch c.kind {
			case "burst":
				a.Move(3, 4)
				a.Move(3, 6)
				a.Move(3, 5)
				emit(true, "burst")
			case "move":
				a.Move(3, c.index)
				emit(true, "move")
			case "recreate":
				a.Recreate(3)
				emit(true, "recreate")
			case "resize":
				a.Resize(1240, 880)
				emit(true, "resize")
			case "stall":
				emit(true, "stall begin")
				end := time.Now().Add(700 * time.Millisecond)
				v := uint64(1)
				for time.Now().Before(end) {
					for i := 0; i < 2048; i++ {
						v = v*1664525 + 1013904223
					}
				}
				runtime.KeepAlive(v)
				emit(true, "stall ended")
			default:
				emit(false, "unknown control")
			}
		}
	}
}

// RunUnified drives scripted native renderer isolation checks.
func RunUnified() {
	out := flag.String("capture", "artifacts", "output directory")
	software := flag.Bool("software", false, "use the SDL software renderer")
	blend := flag.Bool("blend2d", false, "use the experimental Blend2D renderer")
	tiled := flag.Bool("tiled", false, "use experimental retained Blend2D tiles")
	verify := flag.Bool("verify-tiles", false, "compare each tiled frame with full repaint")
	workers := flag.Int("blend2d-workers", 1, "total Blend2D rendering threads")
	mode := flag.String("renderer", "", "select auto (default), cpu or gpu")
	legacyNative := flag.Bool("legacy-native", false, "use legacy SDL geometry for comparison")
	flag.Parse()
	if *tiled {
		*blend = true
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	renderTID := threadid.Current()
	var w *ui.Window
	var atlas *ui.AtlasRenderer
	var e error
	if *mode == "" && !*legacyNative && !*software && !*blend && !*verify && *workers == 1 {
		*mode = "auto"
	}
	if *mode != "" {
		policy, ok := map[string]ui.Renderer{"auto": ui.Auto, "cpu": ui.CPU, "gpu": ui.GPU}[*mode]
		if !ok || *legacyNative || *software || *blend || *verify || *workers != 1 {
			log.Fatal("use -renderer auto|cpu|gpu without legacy flags")
		}
		w, atlas, e = ui.OpenRenderer("Voa - Unified scene", 1160, 820, policy)
	} else {
		w, e = ui.OpenBackend("Voa - Unified scene", 1160, 820, !*software && !*blend)
		if e == nil {
			atlas, e = ui.NewAtlasRenderer(w)
		}
	}
	if e != nil {
		log.Fatal(e)
	}
	defer w.Close()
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
	r := unified.NewRenderer(w, atlas)
	mail := &unified.Mailbox{}
	queue := unified.NewQueue(64)
	ctrl := make(chan cmd, 8)
	acks := make(chan ack, 64)
	stop := make(chan struct{})
	defer close(stop)
	go appLoop(mail, queue.Events(), ctrl, acks, stop)
	must := func(e error) {
		if e != nil {
			log.Fatal(e)
		}
	}
	wait := func() ack {
		select {
		case a := <-acks:
			return a
		case <-time.After(3 * time.Second):
			log.Fatal("app timed out")
			return ack{}
		}
	}
	control := func(k string, i int) ack { ctrl <- cmd{k, i}; return wait() }
	send := func(e unified.Event) ack {
		if !queue.Offer(e) {
			log.Fatal("queue unexpectedly full")
		}
		return wait()
	}
	start := time.Now()
	syncScene := func() {
		r.Advance(time.Since(start))
		s, ok, e := mail.After(r.Current.Revision)
		must(e)
		if ok {
			must(r.Apply(s))
		}
		_, e = engine.AwaitFixtureFrame(w, func() (ui.AtlasStats, error) { return r.Present("") })
		must(e)
	}
	native := func(i ui.NativeInput) unified.Event {
		raw, e := w.InjectInput(i)
		must(e)
		v, ok := r.Displayed.Event(raw)
		if !ok {
			log.Fatalf("native event unresolved %+v", raw)
		}
		return v
	}
	point := func(id int, kind string) ui.NativeInput {
		x, y, ok := r.Displayed.Point(id, kind)
		if !ok {
			log.Fatalf("missing displayed target %d %s", id, kind)
		}
		return ui.NativeInput{Kind: 2, X: x, Y: y}
	}
	click := func(id int, kind string) ack { return send(native(point(id, kind))) }
	must(os.MkdirAll(*out, 0755))
	initial := wait()
	if initial.AppTID == renderTID {
		log.Fatal("not separate threads")
	}
	syncScene()
	first := click(3, "focus")
	if !first.Accepted || first.Focus != 3 {
		log.Fatal(first)
	}
	syncScene()
	edited := send(native(ui.NativeInput{Kind: 4, Text: " [typed]"}))
	if !edited.Accepted || edited.Title3 != "Verify keyed list reconciliation [typed]" {
		log.Fatal(edited)
	}
	syncScene()
	stable := r.Tree.Nodes["task:3:1"]
	oldRevision := r.Displayed.Revision
	oldCheckbox := point(3, "toggle")
	oldFocus4 := point(4, "focus")
	burst := control("burst", 0)
	if burst.Revision != oldRevision+3 {
		log.Fatal(burst)
	}
	// Native event arrives from the still-presented old frame after app already moved row 3.
	staleClick := native(oldCheckbox)
	if staleClick.Revision != oldRevision || staleClick.Target.ID != 3 {
		log.Fatal("wrong old-frame target")
	}
	toggled := send(staleClick)
	if !toggled.Accepted || !toggled.Done3 || toggled.Done4 {
		log.Fatal("stale click changed wrong row", toggled)
	}
	syncScene()
	if r.Tree.Nodes["task:3:1"] != stable || r.Skipped < 2 {
		log.Fatal("lost keyed node/coalescing")
	}
	// Use saved text from displayed focused row 3 then move focus via another old-frame click.
	oldKey := native(ui.NativeInput{Kind: 4, Text: " WRONG"})
	// Focus event for row 4 generated from current displayed hit geometry, not by slot.
	currentFocus := point(4, "focus")
	_ = oldFocus4
	focused := send(native(currentFocus))
	if !focused.Accepted || focused.Focus != 4 {
		log.Fatal(focused)
	}
	rejected := send(oldKey)
	if rejected.Accepted || rejected.Reason != "stale focus token" || rejected.Title3 != edited.Title3 {
		log.Fatal("stale key accepted", rejected)
	}
	syncScene()
	// Save event of old incarnation before deleting and recreating task ID 3.
	oldIncarnation := native(point(3, "toggle"))
	if oldIncarnation.Target.Epoch != 1 {
		log.Fatal(oldIncarnation)
	}
	recreated := control("recreate", 0)
	if recreated.Epoch3 != 2 {
		log.Fatal(recreated)
	}
	denied := send(oldIncarnation)
	if denied.Accepted || denied.Done3 || denied.Reason != "obsolete or hidden target" {
		log.Fatal("recreated ID accepted stale click", denied)
	}
	syncScene()
	if r.Tree.Nodes["task:3:1"] != nil || r.Tree.Nodes["task:3:2"] == nil || r.Disposed < 1 {
		log.Fatal("retired row lifetime")
	}
	// Begin another reorder and present its inverse pose. Then stall app on a separate OS thread.
	control("move", 7)
	syncScene()
	oldPos := r.Position(3)
	stall := control("stall", 0)
	if stall.Reason != "stall begin" {
		log.Fatal(stall)
	}
	stallStart := time.Now()
	frames := 0
	positions := map[int]bool{}
	bytes := 0
	var queued unified.Event
	queuedOK := false
	for time.Since(stallStart) < 580*time.Millisecond {
		r.Advance(time.Since(start))
		st, e := r.Present("")
		must(e)
		if !st.Deferred {
			frames++
			bytes += st.UploadBytes
			positions[int(r.Position(3))] = true
		}
		if !queuedOK && time.Since(stallStart) > 160*time.Millisecond {
			queued = native(ui.NativeInput{Kind: 4, Text: " [queued]"})
			if queued.Target.ID != 4 || !queue.Offer(queued) {
				log.Fatal("input not enqueued during stall")
			}
			queuedOK = true
		}
		time.Sleep(8 * time.Millisecond)
	}
	ended := wait()
	if ended.Reason != "stall ended" {
		log.Fatal(ended)
	}
	queuedAck := wait()
	if !queuedAck.Accepted || queuedAck.Title4 != "Measure dirty rectangle uploads [queued]" {
		log.Fatal(queuedAck)
	}
	if frames < 35 || len(positions) < 8 || bytes != 0 || math.Abs(r.Position(3)-oldPos) < 10 {
		log.Fatalf("stall motion failed %d %d %d", frames, len(positions), bytes)
	}
	syncScene()
	// Resize via application snapshot -> real native SDL window and new drawable.
	resized := control("resize", 0)
	syncScene()
	if w.Width != 1240 || w.Height != 880 || r.Displayed.Focus.ID != 4 || resized.Focus != 4 {
		log.Fatal("resize lost viewport or focus")
	}
	// Let reorder settle and re-present. Hit-testing after actual resize must still target the intended key.
	r.Advance(time.Since(start) + 3*time.Second)
	_, e = engine.AwaitFixtureFrame(w, func() (ui.AtlasStats, error) { return r.Present(filepath.Join(*out, "unified-after.png")) })
	must(e)
	_, e = engine.AwaitFixtureFrame(w, func() (ui.AtlasStats, error) {
		return atlas.Frame(r.Tree.Root, true, filepath.Join(*out, "unified-reference.png"))
	})
	must(e)
	final := click(3, "toggle")
	if !final.Accepted || !final.Done3 || final.Done4 {
		log.Fatal("resized hit wrong row", final)
	}
	s, ok, e := mail.After(r.Current.Revision)
	must(e)
	if !ok {
		log.Fatal("missing final revision")
	}
	must(r.Apply(s))
	_, e = engine.AwaitFixtureFrame(w, func() (ui.AtlasStats, error) { return r.Present(filepath.Join(*out, "unified-after.png")) })
	must(e)
	_, e = engine.AwaitFixtureFrame(w, func() (ui.AtlasStats, error) {
		return atlas.Frame(r.Tree.Root, true, filepath.Join(*out, "unified-reference.png"))
	})
	must(e)
	name, device := w.Backend()
	if atlas.OwnCPU() {
		if w.HostBackend() == "sdl" {
			name, device = "voa-cpu", "Voa raster / SDL software presentation"
		} else {
			name, device = "voa-cpu", "Voa raster / native "+w.HostBackend()+" presentation"
		}
	} else if *blend {
		name, device = "blend2d", "cpu / SDL software presentation"
	}
	report := map[string]any{"logical_rows": 1000, "rows_presented": len(r.Tree.Rows), "skipped_scene_revisions": r.Skipped, "retained_row_reuses": r.Reused, "disposed_row_tracks": r.Disposed, "old_scene_click_correct": true, "old_focus_key_rejected": true, "old_incarnation_rejected": true, "queued_text_delivered_after_stall": true, "stall_motion_frames": frames, "stall_distinct_row_positions": len(positions), "stall_glyph_upload_bytes": bytes, "stale_click_revision": oldRevision, "final_revision": final.Revision, "final_title3": final.Title3, "final_title4": final.Title4, "native_size": []int{w.Width, w.Height}, "drawable_rebuilds": r.DrawableRebuilds, "app_tid": initial.AppTID, "render_tid": renderTID, "renderer": name, "device": device}
	data, e := json.MarshalIndent(report, "", "  ")
	must(e)
	must(os.WriteFile(filepath.Join(*out, "unified-report.json"), data, 0644))
	fmt.Println(string(data))
}
