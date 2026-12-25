//go:build nativevulkan && (linux || (windows && amd64))

package vulkan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func rect(x, y, w, h float32, rgba [4]float32) []Vertex {
	point := func(px, py float32) Vertex {
		return Vertex{X: px, Y: py, R: rgba[0], G: rgba[1], B: rgba[2], A: rgba[3]}
	}
	return []Vertex{point(x, y), point(x+w, y), point(x+w, y+h), point(x, y), point(x+w, y+h), point(x, y+h)}
}

func until(t *testing.T, op func() (bool, error)) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		ok, err := op()
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("Vulkan progress timeout")
}

func TestHeadlessGPU(t *testing.T) {
	if os.Getenv("VOA_VULKAN_HEADLESS") != "1" {
		t.Skip("requires explicit headless WSI and Vulkan validation layers")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d, err := Open(Surface{Headless: true, Validation: true, Readback: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if n := d.Close(); n != 0 {
			t.Errorf("Vulkan validation at teardown: %d", n)
		}
	}()
	vertices := rect(0, 0, 20, 20, [4]float32{1, 0, 0, 1})
	vertices = append(vertices, rect(20, 0, 20, 20, [4]float32{0, 0, 1, 1})...)
	vertices = append(vertices, rect(0, 20, 20, 20, [4]float32{0, 0, 0, 0.5})...)
	batches := []Batch{{0, 6, 0, 0, 100, 100}, {6, 6, 25, 5, 10, 10}, {12, 6, 0, 0, 100, 100}}
	mask := rect(40, 20, 20, 20, [4]float32{0, 0, 0, 1})
	for i := range mask {
		mask[i].U = (mask[i].X-40)/20/AtlasSize + 0.5/AtlasSize
		mask[i].V = 0.5 / AtlasSize
		mask[i].Mask = 1
	}
	vertices = append(vertices, mask...)
	batches = append(batches, Batch{18, 6, 0, 0, 100, 100})
	atlas := Atlas{Pixels: make([]byte, AtlasSize*AtlasSize), Revision: 1}
	atlas.Pixels[0] = 128
	atlas.Pixels[1] = 255

	write := func(w, h uint32) {
		until(t, func() (bool, error) { return d.Draw(w, h, [3]float32{1, 1, 1}, vertices, batches, atlas, false) })
	}
	pixels := func() []byte {
		s := d.Stats()
		out := make([]byte, int(s.Width*s.Height*4))
		until(t, func() (bool, error) { return d.Read(out) })
		return out
	}
	check := func(out []byte, x, y uint32, want [4]byte) [4]byte {
		s := d.Stats()
		i := (x + y*s.Width) * 4
		got := [4]byte(out[i : i+4])
		if s.Format == 44 || s.Format == 50 {
			got[0], got[2] = got[2], got[0]
		}
		for k := range want {
			delta := int(got[k]) - int(want[k])
			if delta < -1 || delta > 1 {
				t.Fatalf("pixel at %d,%d is %v, expected %v (format %d)", x, y, got, want, s.Format)
			}
		}
		return got
	}
	write(100, 100)
	out := pixels()
	red := check(out, 5, 5, [4]byte{255, 0, 0, 255})
	blue := check(out, 30, 10, [4]byte{0, 0, 255, 255})
	clip := check(out, 22, 10, [4]byte{255, 255, 255, 255})
	blend := check(out, 10, 30, [4]byte{188, 188, 188, 255})
	check(out, 42, 25, [4]byte{187, 187, 187, 255})
	check(out, 58, 25, [4]byte{0, 0, 0, 255})
	for i := 0; i < 200; i++ {
		// Change geometry color and resize in the middle of in-flight work.
		vertices[0].R = float32(i % 2)
		write(uint32(100+i/20*4), uint32(100+i/20*3))
	}
	before := d.Stats()
	if ok, err := d.Draw(0, 0, [3]float32{}, nil, nil, Atlas{}, false); ok || err != nil {
		t.Fatalf("zero extent: %v %v", ok, err)
	}
	if after := d.Stats(); after != before {
		t.Fatalf("suspended draw changed counters: %+v != %+v", after, before)
	}
	vertices = rect(0, 0, 20, 20, [4]float32{0, 1, 0, 1})
	batches = batches[:1]
	write(192, 144)
	out = pixels()
	green := check(out, 5, 5, [4]byte{0, 255, 0, 255})
	s := d.Stats()
	if s.Width != 192 || s.Height != 144 || s.Generations != 11 || s.Submitted != 202 || s.Presented != 202 || s.ValidationErrors != 0 || s.AtlasUploads != 2 {
		t.Fatalf("unexpected GPU counters %+v", s)
	}
	t.Logf("%+v", s)
	if path := os.Getenv("VOA_VULKAN_REPORT"); path != "" {
		report := struct {
			Stats
			Red, Blue, Clip, Blend, Green [4]byte
		}{s, red, blue, clip, blend, green}
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(path, "vulkan.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHeadlessCaptureOnDemand(t *testing.T) {
	if os.Getenv("VOA_VULKAN_HEADLESS") != "1" {
		t.Skip("requires explicit headless WSI and Vulkan validation layers")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d, err := Open(Surface{Headless: true, Validation: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if n := d.Close(); n != 0 {
			t.Errorf("validation errors on close: %d", n)
		}
	}()
	draw := func(capture bool) {
		until(t, func() (bool, error) { return d.Draw(120, 100, [3]float32{0.5, 0, 0}, nil, nil, Atlas{}, capture) })
	}
	pixels := make([]byte, 120*100*4)
	draw(false)
	if _, err := d.Read(pixels); err == nil {
		t.Fatal("uncaptured frame readable")
	}
	draw(true)
	until(t, func() (bool, error) { return d.Read(pixels) })
	s := d.Stats()
	channel := 0
	if s.Format == 44 || s.Format == 50 {
		channel = 2
	}
	if v := pixels[channel]; v < 187 || v > 189 {
		t.Fatal(v)
	}
	draw(false)
	if _, err := d.Read(pixels); err == nil {
		t.Fatal("stale capture exposed")
	}
	if s = d.Stats(); s.Presented != 3 || s.ValidationErrors != 0 {
		t.Fatal(s)
	}
}

func TestHeadlessIncrementalAtlas(t *testing.T) {
	if os.Getenv("VOA_VULKAN_HEADLESS") != "1" {
		t.Skip("requires explicit headless WSI and validation")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d, err := Open(Surface{Headless: true, Validation: true, Readback: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if n := d.Close(); n != 0 {
			t.Errorf("validation errors: %d", n)
		}
	}()
	v := rect(0, 0, 8, 8, [4]float32{0, 0, 0, 1})
	for i := range v {
		v[i].Mask = 1
		v[i].U = 0.5 / AtlasSize
		v[i].V = 0.5 / AtlasSize
	}
	b := []Batch{{0, 6, 0, 0, 32, 32}}
	a := Atlas{Revision: 1, Pixels: make([]byte, AtlasSize*AtlasSize)}
	draw := func(want byte) {
		until(t, func() (bool, error) { return d.Draw(32, 32, [3]float32{1, 1, 1}, v, b, a, false) })
		p := make([]byte, 32*32*4)
		until(t, func() (bool, error) { return d.Read(p) })
		if p[0] != want || p[1] != want || p[2] != want {
			t.Fatalf("mask %v, expected %d", p[:4], want)
		}
	}
	draw(255)
	draw(255)
	base := d.Stats()
	a.Pixels[0] = 255
	if !a.Record(2, 0, 0, 1, 1) {
		t.Fatal("change rejected")
	}
	draw(0)
	draw(0)
	s := d.Stats()
	if s.AtlasBytes-base.AtlasBytes != 2 {
		t.Fatalf("expected one byte per slot, got %d", s.AtlasBytes-base.AtlasBytes)
	}
	// Both slots missed two overlapping changes; copy the final rectangle once.
	a.Pixels[0] = 0
	a.Record(3, 0, 0, 1, 1)
	a.Pixels[0] = 255
	a.Record(4, 0, 0, 1, 1)
	draw(0)
	draw(0)
	s2 := d.Stats()
	if s2.AtlasBytes-s.AtlasBytes != 2 || s2.ValidationErrors != 0 {
		t.Fatal(s2)
	}
	// Dropped history must force complete replacement rather than stale sampling.
	a = Atlas{Revision: 500, Pixels: make([]byte, AtlasSize*AtlasSize), Base: 500}
	draw(255)
	draw(255)
	if got := d.Stats().AtlasBytes - s2.AtlasBytes; got != 2*AtlasSize*AtlasSize {
		t.Fatal(got)
	}
	t.Logf("delta: two one-byte GPU uploads vs two full 1 MiB atlases; overlap coalesced, history gap fully replaced")
}
