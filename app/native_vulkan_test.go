//go:build nativevulkan && (linux || (windows && amd64))

package app

import (
	"bytes"
	"os"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/platform"
	engine "github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/ui"
)

func TestVulkanTypedScene(t *testing.T) {
	if os.Getenv("VOA_VULKAN_HEADLESS") != "1" {
		t.Skip("requires explicit headless Vulkan validation")
	}
	w, atlas, err := platform.OpenVulkanFixture(400, 300)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	defer atlas.Close()
	if name, _ := w.Backend(); name != "native Vulkan" {
		t.Fatal(name)
	}
	p := fixture()
	p.View = func(v *View[string], m sample) *ui.Node {
		label, swatch := "Before edit", "bg-red-600"
		if m.Count > 0 {
			label, swatch = "Edited through typed reducer", "bg-blue-600"
		}
		return ui.Box("bg-white p-4 gap-2",
			ui.Box("h-10 w-24 "+swatch),
			v.Action("edit", ui.Button(label, "bg-zinc-950 text-white h-10 w-64", nil), "saved"),
			ui.Text("Crisp fractional text 0123", "text-sm text-zinc-950"),
			ui.Box("bg-zinc-950 h-10 w-64", ui.Text("Light on dark", "text-sm text-white")),
		)
	}
	s, err := NewStory(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := engine.NewRenderer(w, atlas)
	present := func(width, height int) {
		snap, ok, err := s.a.mail.After(0)
		if !ok || err != nil {
			t.Fatalf("snapshot %v %v", ok, err)
		}
		snap.Width, snap.Height = width, height
		if err = r.Apply(snap); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			st, e := r.Present("")
			if e != nil {
				t.Fatal(e)
			}
			if !st.Deferred {
				if r.Displayed.Revision != snap.Revision {
					t.Fatal("missing presented revision")
				}
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("GPU presentation timeout")
	}
	present(400, 300)
	before, err := w.VulkanFixturePixels()
	if err != nil {
		t.Fatal(err)
	}
	var red, gray, white, black int
	for i := 0; i < len(before.Pix); i += 4 {
		r, g, b := before.Pix[i], before.Pix[i+1], before.Pix[i+2]
		if r > 180 && g < 120 && b < 120 {
			red++
		}
		if r == g && g == b && r > 0 && r < 255 {
			gray++
		}
		if r == 255 && g == 255 && b == 255 {
			white++
		}
		if r <= 12 && g <= 12 && b <= 12 {
			black++
		}
	}
	if red < 100 || gray < 100 || white < 100 || black < 100 {
		t.Fatalf("GPU scene lacks expected pixels: %d %d %d %d", red, gray, white, black)
	}
	if err = s.Send("saved"); err != nil {
		t.Fatal(err)
	}
	present(400, 300)
	after, err := w.VulkanFixturePixels()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(before.Pix, after.Pix) {
		t.Fatal("typed edit did not change GPU pixels")
	}
	if err = s.Send("saved"); err != nil {
		t.Fatal(err)
	}
	present(480, 360)
	resized, err := w.VulkanFixturePixels()
	if err != nil {
		t.Fatal(err)
	}
	if resized.Bounds().Dx() != 480 || resized.Bounds().Dy() != 360 {
		t.Fatal(resized.Bounds())
	}
	stats := w.VulkanFixtureStats()
	if stats.Presented != 3 || stats.ValidationErrors != 0 || stats.Generations != 2 {
		t.Fatal(stats)
	}
	t.Logf("real scene GPU pixels: red=%d antialiased-neutral=%d white=%d black=%d; typed edit and resized GPU target verified", red, gray, white, black)
}
