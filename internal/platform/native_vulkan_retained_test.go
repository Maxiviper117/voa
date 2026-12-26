//go:build !android && nativevulkan && (linux || (windows && amd64))

package platform

import (
	"bytes"
	"fmt"
	"github.com/Maxiviper117/voa/internal/platform/vulkan"
	"image"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/scene"
)

func TestVulkanRetainedMotion(t *testing.T) {
	if os.Getenv("VOA_VULKAN_HEADLESS") != "1" {
		t.Skip("requires native Vulkan validation")
	}
	w, a, e := OpenVulkanFixture(320, 240)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	defer a.Close()
	wr, ar, e := OpenVulkanFixture(320, 240)
	if e != nil {
		t.Fatal(e)
	}
	defer wr.Close()
	defer ar.Close()
	ar.vkGeometry.reference = true
	prepare := func(a *AtlasRenderer) (*Node, *Node) {
		card := scene.Box("w-40 h-16 rounded-xl bg-indigo-600 p-2", scene.Text("Motion 0123", "text-white text-sm"))
		other := scene.Box("w-32 h-16 rounded-lg bg-zinc-100", scene.Text("Clipped text", "text-sm text-zinc-950"))
		root := scene.Box("bg-white p-4 gap-2", card, other, scene.Box("w-32 h-64 bg-zinc-200"))
		if _, e := a.PrepareMotionScene(root); e != nil {
			t.Fatal(e)
		}
		return card, other
	}
	c, o := prepare(a)
	cr, or := prepare(ar)
	present := func(w *Window, a *AtlasRenderer, poses []LayerPose) *image.RGBA {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			st, e := a.MotionFrame(poses, "")
			if e != nil {
				t.Fatal(e)
			}
			if !st.Deferred {
				im, e := w.VulkanFixturePixels()
				if e != nil {
					t.Fatal(e)
				}
				return im
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("present timed out")
		return nil
	}
	compare := func(x, y, scale, angle, opacity float64, exact bool) {
		p := []LayerPose{{Node: c, X: x, Y: y, Scale: scale, Angle: angle, Opacity: opacity}, {Node: o, X: 12, Scale: 1, Opacity: 1}}
		pr := append([]LayerPose(nil), p...)
		pr[0].Node = cr
		pr[1].Node = or
		im, ref := present(w, a, p), present(wr, ar, pr)
		if bytes.Equal(im.Pix, ref.Pix) {
			return
		}
		if exact {
			t.Fatal("integer pose differs from CPU-expanded reference", x, y, opacity)
		}
		// Fractional FP32 shader math can shift a nearest-sampled glyph at
		// an exact texel boundary, but freshly rerasterized shape coverage
		// must be exact. Bound total difference over the entire scene.
		n, maxDelta := 0, 0
		for i := 0; i < len(im.Pix); i += 4 {
			d := 0
			for j := 0; j < 4; j++ {
				delta := int(im.Pix[i+j]) - int(ref.Pix[i+j])
				if delta < 0 {
					delta = -delta
				}
				if delta > d {
					d = delta
				}
			}
			if d > 0 {
				n++
				if d > maxDelta {
					maxDelta = d
				}
			}
		}
		if n > 80 {
			t.Fatalf("fractional pose differs in %d pixels (max %d)", n, maxDelta)
		}
		t.Logf("fractional pose %g/%g: %d of %d pixels differ (max %d)", x, y, n, len(im.Pix)/4, maxDelta)
	}
	compare(0, 0, 1, 0, 1, true)
	compare(1, 0, 1, 0, 1, true)
	base := w.VulkanFixtureStats()
	for i := 0; i < 20; i++ {
		compare(float64(i+2), float64(i%3), 1, 0, .5, true)
	}
	warm := w.VulkanFixtureStats()
	if warm.GeometryBytes != base.GeometryBytes || warm.AtlasBytes != base.AtlasBytes || warm.DynamicBytes != base.DynamicBytes {
		t.Fatal("warm integer pose uploaded geometry", base, warm)
	}
	compare(12.35, 3.7, .84, .4, .8, false)
	compare(25.5, 5.5, 1.35, -.7, 1, false)
	next := w.VulkanFixtureStats()
	if next.GeometryBytes != warm.GeometryBytes || next.DynamicBytes <= warm.DynamicBytes || next.ValidationErrors != 0 {
		t.Fatal("fractional shape did not isolate transient coverage", warm, next)
	}
	t.Logf("warm integer frame geometry %d bytes vs reference %d total; precise motion transient bytes %d", warm.GeometryBytes-base.GeometryBytes, wr.VulkanFixtureStats().GeometryBytes, next.DynamicBytes-warm.DynamicBytes)
}

// BenchmarkNativeVulkanRetained compares the retained path with the original
// CPU-expanded/full-atlas behavior on a genuine headless software ICD. The
// timings are host wall/prepare/submit measurements, not GPU timestamps.
func BenchmarkNativeVulkanRetained(b *testing.B) {
	if os.Getenv("VOA_VULKAN_HEADLESS") != "1" {
		b.Skip("requires explicit headless Vulkan")
	}
	for _, kind := range []string{"pose", "edit", "resize"} {
		for _, reference := range []bool{false, true} {
			name := "retained"
			if reference {
				name = "expanded"
			}
			b.Run(kind+"/"+name, func(b *testing.B) {
				runtime.LockOSThread()
				h := newNativeHostFixture(640, 480)
				if h == nil {
					runtime.UnlockOSThread()
					b.Fatal("fixture unavailable")
				}
				w, a, e := pairVulkanHost(h, vulkan.Surface{Headless: true}, GPU)
				if e != nil {
					b.Fatal(e)
				}
				defer w.Close()
				defer a.Close()
				a.vkGeometry.reference = reference
				label := scene.Text("Text editing", "text-sm text-white")
				card := scene.Box("w-48 h-16 bg-indigo-600 rounded-xl p-2", label)
				children := []*Node{card}
				for i := 0; i < 18; i++ {
					children = append(children, scene.Box("w-48 h-8 rounded-lg bg-zinc-100", scene.Text("Static label 012345", "text-sm text-zinc-950")))
				}
				root := scene.Box("bg-white p-4 gap-1", children...)
				if _, e = a.PrepareMotionScene(root); e != nil {
					b.Fatal(e)
				}
				present := func(i int) AtlasStats {
					for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
						st, e := a.MotionFrame([]LayerPose{{Node: card, X: float64(i % 20), Scale: 1, Opacity: 1}}, "")
						if e != nil {
							b.Fatal(e)
						}
						if !st.Deferred {
							return st
						}
						time.Sleep(time.Millisecond)
					}
					b.Fatal("timeout")
					return AtlasStats{}
				}
				present(0)
				present(1)
				before := w.VulkanFixtureStats()
				var prep, submit time.Duration
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if kind == "edit" {
						label.Label = fmt.Sprintf("Text editing %c", rune('A'+i%26))
						if _, e = a.PrepareMotionScene(root); e != nil {
							b.Fatal(e)
						}
					}
					if kind == "resize" {
						ResizeFixture(w, 640+i%2*16, 480+i%2*16)
					}
					st := present(i + 2)
					prep += st.Prepare
					submit += st.Submit
				}
				b.StopTimer()
				after := w.VulkanFixtureStats()
				b.ReportMetric(float64(prep.Nanoseconds())/float64(b.N), "prepare-ns/op")
				b.ReportMetric(float64(submit.Nanoseconds())/float64(b.N), "submit-ns/op")
				b.ReportMetric(float64(after.StagingBytes-before.StagingBytes)/float64(b.N), "staging-B/op")
				b.ReportMetric(float64(after.AtlasBytes-before.AtlasBytes)/float64(b.N), "atlas-B/op")
				b.ReportMetric(float64(after.GeometryBytes-before.GeometryBytes)/float64(b.N), "geometry-B/op")
			})
		}
	}
}
