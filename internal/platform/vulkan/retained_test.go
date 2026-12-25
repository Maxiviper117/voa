//go:build nativevulkan && (linux || (windows && amd64))

package vulkan

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestHeadlessSlotCatchupAndRetainedGeometry(t *testing.T) {
	if os.Getenv("VOA_VULKAN_HEADLESS") != "1" {
		t.Skip("requires headless Vulkan validation")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	open := func() *Driver {
		d, e := Open(Surface{Headless: true, Validation: true, Readback: true})
		if e != nil {
			t.Fatal(e)
		}
		return d
	}
	d := open()
	defer func() {
		if n := d.Close(); n != 0 {
			t.Errorf("validation errors: %d", n)
		}
	}()
	ref := open()
	defer func() {
		if n := ref.Close(); n != 0 {
			t.Errorf("reference validation errors: %d", n)
		}
	}()
	const width, height = 96, 64
	v := []Vertex{}
	for i, x := range []float32{4, 28, 52} {
		q := rect(x, 4, 12, 12, [4]float32{0, 0, 0, 1})
		for j := range q {
			q[j].Mask = 1
			q[j].U = (float32(i*32) + .5) / AtlasSize
			q[j].V = .5 / AtlasSize
		}
		v = append(v, q...)
	}
	b := []DrawBatch{{Batch: Batch{0, uint32(len(v)), 0, 0, width, height}, Pose: IdentityPose()}}
	a := Atlas{Revision: 1, Pixels: make([]byte, AtlasSize*AtlasSize)}
	a.Pixels[64] = 128 // untouched sentinel.
	capture := func(driver *Driver, full bool) []byte {
		snapshot := a
		revision := uint64(1)
		if full {
			snapshot.Base = 0
			snapshot.Changes = nil
			revision = 0
		}
		until(t, func() (bool, error) {
			return driver.DrawScene(width, height, [3]float32{1, 1, 1}, v, revision, nil, b, snapshot, false)
		})
		pixels := make([]byte, width*height*4)
		until(t, func() (bool, error) { return driver.Read(pixels) })
		return pixels
	}
	compare := func() {
		got, want := capture(d, false), capture(ref, true)
		if !bytes.Equal(got, want) {
			t.Fatal("incremental frame differs from full upload")
		}
	}
	compare()
	compare()
	base := d.Stats()
	// A sees x; B must see both x and y, then A catches up only with y.
	a.Pixels[0] = 255
	a.Record(2, 0, 0, 1, 1)
	compare()
	if s := d.Stats(); s.AtlasBytes-base.AtlasBytes != 1 {
		t.Fatal(s)
	}
	a.Pixels[32] = 255
	a.Record(3, 32, 0, 1, 1)
	before := d.Stats()
	if ok, e := d.DrawScene(0, height, [3]float32{1, 1, 1}, v, 1, nil, b, a, false); ok || e != nil {
		t.Fatalf("zero extent %v %v", ok, e)
	}
	if after := d.Stats(); after.Submitted != before.Submitted || after.StagingBytes != before.StagingBytes || after.AtlasBytes != before.AtlasBytes {
		t.Fatal("deferred frame advanced residency", after)
	}
	compare()
	if s := d.Stats(); s.AtlasBytes-before.AtlasBytes != 2 {
		t.Fatal(s)
	}
	compare()
	if s := d.Stats(); s.AtlasBytes-base.AtlasBytes != 4 || s.GeometryBytes != base.GeometryBytes || s.StagingBytes-base.StagingBytes != 4 {
		t.Fatal(s)
	}
	// GPU pose moves only the batch; full reupload reference uses the same
	// shader. No geometry or atlas writes on either already warm slot.
	delta := d.Stats().AtlasBytes - base.AtlasBytes
	base = d.Stats()
	for i := 0; i < 20; i++ {
		b[0].Pose.X = float32(i % 10)
		b[0].Pose.Opacity = float32(i%4+1) / 4
		compare()
	}
	if s := d.Stats(); s.StagingBytes != base.StagingBytes || s.ValidationErrors != 0 {
		t.Fatal(s)
	}
	if path := os.Getenv("VOA_VULKAN_RETAINED_REPORT"); path != "" {
		s := d.Stats()
		report := map[string]uint64{"atlas_delta": delta, "warm_staging": s.StagingBytes - base.StagingBytes, "warm_geometry": s.GeometryBytes - base.GeometryBytes, "warm_frames": s.Presented - base.Presented, "validation": uint64(s.ValidationErrors), "exact_frames": s.Presented}
		data, e := json.Marshal(report)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(path, "retained.json"), data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("slot catch-up and sentinel pixel exact; 4 incremental atlas bytes, zero staging bytes across 20 warmed pose moves")
}
