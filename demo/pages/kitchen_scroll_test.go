package pages

import (
	"context"
	"github.com/Maxiviper117/voa/app"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/ui"
)

func TestKitchenScrollAfterResize(t *testing.T) {
	k, story, err := KitchenStory()
	if err != nil {
		t.Fatal(err)
	}
	defer story.Close()
	root := k.Focus.Root
	layout := func(h float64) { root.Layout(ui.Rect{W: 1320, H: h}) }
	layout(924)
	body := root.Children[1].Children[0]
	side := root.Children[0].Children[2]
	footer := root.Children[1].Children[1]
	layout(460)
	if body.Children[0].Bounds.H <= body.Bounds.H || side.Children[0].Bounds.H <= side.Bounds.H {
		t.Fatal("reduced window should overflow both viewports")
	}
	b := k.Dialog.Open.Root.Bounds
	if b.Y < body.Bounds.Y+body.Bounds.H {
		t.Fatalf("expected dialog below viewport: %+v", b)
	}
	wheel := func(n *ui.Node, delta float64) {
		t.Helper()
		if err := story.Control(ui.ControlInput{Kind: 10, X: n.Bounds.X + n.Bounds.W/2, Y: n.Bounds.Y + n.Bounds.H/2, ScrollY: delta}); err != nil {
			t.Fatal(err)
		}
		layout(460)
	}
	wheel(body, 5000)
	if body.ScrollY <= 0 || side.ScrollY != 0 {
		t.Fatal("content and sidebar should scroll independently")
	}
	if footer.Bounds.Y+footer.Bounds.H > 460 || k.Dialog.Open.Root.Bounds.Y+k.Dialog.Open.Root.Bounds.H > body.Bounds.Y+body.Bounds.H {
		t.Fatal("footer or last control inaccessible")
	}
	// A click at a scrolled-out control's former location cannot activate it.
	wheel(body, -5000)
	hidden := k.Dialog.Open.Root.Bounds
	if e := story.Control(ui.ControlInput{Kind: 2, X: hidden.X + hidden.W/2, Y: hidden.Y + hidden.H/2}); e != nil {
		t.Fatal(e)
	}
	if k.Focus.OverlayOpen() {
		t.Fatal("clipped control accepted click")
	}
	if body.ScrollY != 0 {
		t.Fatal("top clamp")
	}
	wheel(side, 5000)
	last := k.Menu[len(k.Menu)-1]
	if last.Root.Bounds.Y+last.Root.Bounds.H > side.Bounds.Y+side.Bounds.H {
		t.Fatal("last sidebar link inaccessible")
	}
	k.Focus.Focus(k.Menu[0], true)
	layout(460)
	if b := k.Menu[0].Root.Bounds; b.Y < side.Bounds.Y || b.Y+b.H > side.Bounds.Y+side.Bounds.H || body.ScrollY != 0 {
		t.Fatal("keyboard focus did not reveal top menu link")
	}
	k.Focus.Focus(k.Dialog.Open, true)
	layout(460)
	if c := k.Dialog.Open.Root.Bounds; c.Y < body.Bounds.Y || c.Y+c.H > body.Bounds.Y+body.Bounds.H {
		t.Fatal("keyboard focus did not reveal bottom control")
	}
	layout(1200)
	if body.Children[0].Bounds.Y != body.Bounds.Y || side.Children[0].Bounds.Y != side.Bounds.Y {
		t.Fatal("expanding should clamp displayed offsets")
	}
}

func TestNativeKitchenScroll(t *testing.T) {
	if os.Getenv("VOA_ACTOR_NATIVE") != "cpu" {
		t.Skip("set VOA_ACTOR_NATIVE=cpu for real native capture")
	}
	k, story, err := KitchenStory()
	if err != nil {
		t.Fatal(err)
	}
	defer story.Close()
	w, a, err := ui.OpenRenderer("kitchen resize scroll", 1320, 924, ui.CPU)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	defer a.Close()
	dir := os.Getenv("VOA_KITCHEN_SCROLL_CAPTURE")
	if dir == "" {
		dir = t.TempDir()
	} else if err = os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	draw := func(name string) {
		t.Helper()
		path := ""
		if name != "" {
			path = filepath.Join(dir, name+".png")
		}
		if _, e := a.Frame(k.Focus.Root, true, path); e != nil {
			t.Fatal(e)
		}
	}
	draw("full")
	if e := a.RecreateDrawable(1320, 460); e != nil {
		t.Fatal(e)
	}
	draw("short-top")
	root := k.Focus.Root
	body, side := root.Children[1].Children[0], root.Children[0].Children[2]
	wheel := func(n *ui.Node, d float64) {
		t.Helper()
		b := n.Bounds
		input, e := w.InjectControl(ui.ControlInput{Kind: 10, X: b.X + b.W/2, Y: b.Y + b.H/2, ScrollY: d})
		if e != nil {
			t.Fatal(e)
		}
		if input.ScrollY != d {
			t.Fatalf("wheel delta round trip %v != %v", input.ScrollY, d)
		}
		if e = story.Control(input); e != nil {
			t.Fatal(e)
		}
		draw("")
	}
	wheel(body, 1024)
	draw("short-bottom")
	// Neither fixed chrome region may be affected by the gallery's motion.
	openImage := func(n string) *os.File {
		f, e := os.Open(filepath.Join(dir, n+".png"))
		if e != nil {
			t.Fatal(e)
		}
		return f
	}
	before := openImage("short-top")
	defer before.Close()
	after := openImage("short-bottom")
	defer after.Close()
	im1, e := png.Decode(before)
	if e != nil {
		t.Fatal(e)
	}
	im2, e := png.Decode(after)
	if e != nil {
		t.Fatal(e)
	}
	footer := root.Children[1].Children[1].Bounds
	for y := 0; y < 460; y++ {
		for x := 0; x < 1320; x++ {
			if x < 222 || float64(y) >= footer.Y {
				if im1.At(x, y) != im2.At(x, y) {
					t.Fatalf("scroll painted outside viewport at %d,%d", x, y)
				}
			}
		}
	}
	// A native press, absolute move and release drag the real thumb to top.
	thumb := body.Children[1].Bounds
	drag := func(kind int, x, y float64) {
		t.Helper()
		v, e := w.InjectControl(ui.ControlInput{Kind: kind, X: x, Y: y})
		if e != nil {
			t.Fatal(e)
		}
		if e = story.Control(v); e != nil {
			t.Fatal(e)
		}
		draw("")
	}
	drag(7, thumb.X+thumb.W/2, thumb.Y+thumb.H/2)
	drag(6, thumb.X+thumb.W/2, body.Bounds.Y+1)
	drag(2, thumb.X+thumb.W/2, body.Bounds.Y+1)
	if body.ScrollY != 0 {
		t.Fatalf("drag did not return to top: %v", body.ScrollY)
	}
	wheel(body, 1024)
	dialog := k.Dialog.Open.Root.Bounds
	if dialog.Y < body.Bounds.Y || dialog.Y+dialog.H > body.Bounds.Y+body.Bounds.H {
		t.Fatalf("dialog not fully visible: %v, viewport %v", dialog, body.Bounds)
	}
	// Modal activation uses the same clipped native hit path.
	input, e := w.InjectControl(ui.ControlInput{Kind: 2, X: dialog.X + dialog.W/2, Y: dialog.Y + dialog.H/2})
	if e != nil {
		t.Fatal(e)
	}
	if e = story.Control(input); e != nil {
		t.Fatal(e)
	}
	if !k.Focus.OverlayOpen() {
		t.Fatal("scrolled control cannot activate")
	}
	if e = story.Control(ui.ControlInput{Kind: 5, Key: 27}); e != nil {
		t.Fatal(e)
	}
	draw("")
	wheel(side, 1024)
	draw("short-sidebar")
	last := k.Menu[len(k.Menu)-1].Root.Bounds
	if last.Y < side.Bounds.Y || last.Y+last.H > side.Bounds.Y+side.Bounds.H {
		t.Fatal("last sidebar item clipped")
	}
	input, e = w.InjectControl(ui.ControlInput{Kind: 2, X: last.X + last.W/2, Y: last.Y + last.H/2})
	if e != nil {
		t.Fatal(e)
	}
	if e = story.Control(input); e != nil {
		t.Fatal(e)
	}
	draw("short-last-page")
	if story.Model().Page != "Agent actions" || body.ScrollY != 0 {
		t.Fatal("navigation did not reset content offset")
	}
	if e = a.RecreateDrawable(1320, 924); e != nil {
		t.Fatal(e)
	}
	draw("restored")
	if side.Children[0].Bounds.Y != side.Bounds.Y {
		t.Fatal("expanded native view did not reset layout")
	}
}

func TestNativeKitchenScrollActor(t *testing.T) {
	if os.Getenv("VOA_ACTOR_NATIVE") != "cpu" {
		t.Skip("set VOA_ACTOR_NATIVE=cpu")
	}
	p := NewKitchen()
	p.Window.Height = 460
	p.Window.Renderer = ui.CPU
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	_, err := app.Play(ctx, p,
		app.Interaction{X: 900, Y: 200, ScrollY: 1024},
		app.Interaction{Click: "Open dialog"},
		app.Interaction{Key: 27},
		app.Interaction{X: 100, Y: 230, ScrollY: 1024},
		app.Interaction{Click: "Agent actions"},
		app.Interaction{WaitFor: "Agent actions"},
		app.Interaction{Click: "Agent toggle"},
		app.Interaction{WaitFor: "Applied through shared control"},
	)
	if err != nil {
		t.Fatal(err)
	}
}
