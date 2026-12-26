//go:build !android && (linux || (windows && amd64))

package platform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
)

type cpuDeferredReport struct {
	InitialBytes, DeferredBytes, CatchupBytes, ResizeBytes, MotionBytes int
	DeferredFrames, CapturesSuppressed                                  int
	Exact, Idle, PriorUnchanged                                         bool
}

func TestCPUDeferredContract(t *testing.T) {
	w, a, err := OpenCPUFixture(400, 300)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	defer a.Close()
	target := w.cpuPresent.target.(*fixtureCPUSurface)
	text := scene.Text("Initial", "text-lg")
	card := scene.Box("size-20 bg-indigo-600 rounded-lg", text)
	root := scene.Box("bg-white p-4 gap-4", card)
	var report cpuDeferredReport
	st, err := a.Frame(root, true, "")
	if err != nil || st.Deferred || st.PresentationBytes != 400*300*4 {
		t.Fatalf("initial: %+v %v", st, err)
	}
	report.InitialBytes = st.PresentationBytes
	before := slices.Clone(target.frame.Pixels)
	shot := filepath.Join(t.TempDir(), "deferred.png")
	checkDeferred := func(st AtlasStats, err error) {
		t.Helper()
		if err != nil || !st.Deferred || st.PresentationBytes != 0 || w.state.valid || w.cpuPresent.frame.Valid() {
			t.Fatalf("deferred frame was acknowledged: %+v %v", st, err)
		}
		if _, err := os.Stat(shot); !os.IsNotExist(err) {
			t.Fatalf("stale screenshot written: %v", err)
		}
		if !slices.Equal(before, target.frame.Pixels) {
			t.Fatal("deferred frame modified prior presentation")
		}
		report.DeferredFrames++
		report.CapturesSuppressed++
		report.DeferredBytes += st.PresentationBytes
	}
	SetCPUFixtureBlocked(w, true)
	text.Label = "First change"
	checkDeferred(a.Frame(root, true, shot))
	text.Label = "Second change"
	checkDeferred(a.Frame(root, true, shot))
	checkDeferred(a.Frame(root, false, shot))
	report.PriorUnchanged = true
	SetCPUFixtureBlocked(w, false)
	st, err = a.Frame(root, false, shot)
	if err != nil || st.Deferred || st.PresentationBytes != 400*300*4 || !slices.Equal(target.frame.Pixels, a.own.Canvas().Surface.Pixels) {
		t.Fatalf("full catchup: %+v %v", st, err)
	}
	report.CatchupBytes = st.PresentationBytes
	if _, err = os.Stat(shot); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(shot); err != nil {
		t.Fatal(err)
	}
	before = slices.Clone(target.frame.Pixels)
	SetCPUFixtureBlocked(w, true)
	ResizeFixture(w, 440, 320)
	checkDeferred(a.Frame(root, true, shot))
	SetCPUFixtureBlocked(w, false)
	st, err = a.Frame(root, false, shot)
	if err != nil || st.Deferred || st.PresentationBytes != 440*320*4 || !slices.Equal(target.frame.Pixels, a.own.Canvas().Surface.Pixels) {
		t.Fatalf("resize catchup: %+v %v", st, err)
	}
	report.ResizeBytes = st.PresentationBytes
	if err = os.Remove(shot); err != nil {
		t.Fatal(err)
	}
	if _, err = a.PrepareMotionScene(root); err != nil {
		t.Fatal(err)
	}
	pose := []LayerPose{{Node: card, X: 15, Scale: 1, Opacity: 1}}
	if st, err = a.MotionFrame(pose, ""); err != nil || st.Deferred {
		t.Fatal(st, err)
	}
	before = slices.Clone(target.frame.Pixels)
	SetCPUFixtureBlocked(w, true)
	pose[0].X = 80
	checkDeferred(a.MotionFrame(pose, shot))
	pose[0].X = 110
	checkDeferred(a.MotionFrame(pose, shot))
	SetCPUFixtureBlocked(w, false)
	st, err = a.MotionFrame(pose, shot)
	if err != nil || st.Deferred || st.PresentationBytes != 440*320*4 || !slices.Equal(target.frame.Pixels, a.own.Canvas().Surface.Pixels) {
		t.Fatalf("motion catchup: %+v %v", st, err)
	}
	report.MotionBytes = st.PresentationBytes
	report.Exact = true
	st, err = a.MotionFrame(pose, "")
	if err != nil || st.Deferred || st.PresentationBytes != 0 || st.GeometryCalls != 0 {
		t.Fatal(st, err)
	}
	report.Idle = true
	if dir := os.Getenv("VOA_CPU_DEFERRED_REPORT"); dir != "" {
		data, e := json.MarshalIndent(report, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "cpu-deferred.json"), data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("%+v", report)
}
