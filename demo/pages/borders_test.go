package pages

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/ui"
)

// Set VOA_BORDER_DIR to retain captures. Scale geometry in device pixels so
// the same matrix runs without changing desktop DPI or resampling screenshots.
func TestNativeBorders(t *testing.T) {
	dir := os.Getenv("VOA_BORDER_DIR")
	if dir == "" {
		t.Skip("set VOA_BORDER_DIR for native CPU/GPU captures")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, backend := range []struct {
		name   string
		policy ui.Renderer
	}{{"cpu", ui.CPU}, {"gpu", ui.GPU}} {
		t.Run(backend.name, func(t *testing.T) {
			page, story, err := BehaviorStory()
			if err != nil {
				t.Fatal(err)
			}
			defer story.Close()
			w, a, err := ui.OpenRenderer("Border coverage", 1320, 1040, backend.policy)
			if err != nil {
				t.Fatal(err)
			}
			defer w.Close()
			defer a.Close()
			t.Log(w.Backend())
			frame := func(n *ui.Node, path string) {
				if _, err := a.Frame(n, true, path); err != nil {
					t.Fatal(err)
				}
			}
			root := page.Focus.Root
			frame(root, filepath.Join(dir, backend.name+"-lab.png"))
			report := checkHollowBorder(t, frame, filepath.Join(dir, backend.name+"-hollow.png"))
			var buttons []*ui.Node
			var visit func(*ui.Node)
			visit = func(n *ui.Node) {
				if n.Style.Border && (n.Label == "Previous" || n.Label == "Next 5" || n.Label == "Jump 500") {
					buttons = append(buttons, n)
				}
				for _, c := range n.Children {
					visit(c)
				}
			}
			visit(root)
			if len(buttons) != 3 {
				t.Fatalf("found %d buttons", len(buttons))
			}
			for _, pct := range []int{100, 125, 150, 200} {
				scale := float64(pct) / 100
				fixture := ui.Box("bg-white")
				scope := ui.NewRuntime().Scope()
				defer scope.Dispose()
				for i, b := range buttons {
					r := b.Bounds
					x, y := r.X+r.W/2, r.Y+r.H/2
					normal := *b
					page.Focus.Handle(ui.ControlInput{Kind: 6, X: x, Y: y})
					hover := *b
					page.Focus.Handle(ui.ControlInput{Kind: 7, X: x, Y: y})
					down := *b
					page.Focus.Handle(ui.ControlInput{Kind: 6})
					opts := molecules.Outline()
					opts.Disabled = scope.State(true)
					disabled := ui.ActionButton(scope, b.Label, nil, opts)
					for j, n := range []*ui.Node{&normal, &hover, &down, disabled.Root} {
						n.Absolute = &ui.Rect{X: (10 + float64(i)*140) * scale, Y: (10 + float64(j)*50) * scale, W: r.W * scale, H: r.H * scale}
						n.Style.Radius *= scale
						n.Style.Size *= scale
						n.Style.BorderWidth = max(1, n.Style.BorderWidth) * scale
						fixture.Children = append(fixture.Children, n)
					}
				}
				samples := []*ui.Node{}
				for i, radius := range []float64{4, 8, 12, 16} {
					n := ui.Box("border bg-white")
					n.Style.Stroke = 0x010101
					n.Style.Radius = radius * scale
					n.Style.BorderWidth = []float64{1, 1, 1.5, 2}[i] * scale
					n.Absolute = &ui.Rect{X: (10+float64(i)*120)*scale + float64(i)*.25, Y: 220*scale + .25, W: (80 + float64(i)*3) * scale, H: 38 * scale}
					samples = append(samples, n)
					fixture.Children = append(fixture.Children, n)
				}
				path := filepath.Join(dir, fmt.Sprintf("%s-%d.png", backend.name, pct))
				frame(fixture, path)
				report.WorstCorner[pct] = checkCorners(t, path, samples)
				var times []time.Duration
				for i := 0; i < 65; i++ {
					start := time.Now()
					frame(fixture, "")
					if i >= 5 {
						times = append(times, time.Since(start))
					}
				}
				slices.Sort(times)
				t.Logf("%d%% frame wall p50 %v p95 %v", pct, times[29], times[56])
			}
			data, err := json.Marshal(report)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, backend.name+".json"), data, 0644); err != nil {
				t.Fatal(err)
			}
		})
	}
}

type borderReport struct {
	CenterError, RingError int
	WorstCorner            map[int]float64
}

// An inherited solid color cannot reproduce a sibling under a transparent
// border. Check both halves of the opening, the stroke and the focus ring.
func checkHollowBorder(t *testing.T, frame func(*ui.Node, string), path string) borderReport {
	report := borderReport{WorstCorner: make(map[int]float64)}
	stripe := ui.Box("")
	stripe.Absolute = &ui.Rect{X: 40, Y: 0, W: 100, H: 100}
	stripe.Style.BG = 0x123456
	ring := ui.Box("border")
	ring.Absolute = &ui.Rect{X: 10, Y: 10, W: 80, H: 40}
	ring.Style.Radius = 8
	ring.Style.Stroke = 0x010101
	ring.Style.RingWidth = 2
	ring.Style.RingColor = 0xabcdef
	frame(ui.Box("bg-white", stripe, ring), path)
	img := readBorderCapture(t, path)
	for _, sample := range []struct {
		x, y int
		red  int
	}{
		{25, 30, 255}, {60, 30, 0x12}, {60, 10, 1}, {60, 8, 0xab}, {60, 7, 0x12},
	} {
		red, _, _, _ := img.At(sample.x, sample.y).RGBA()
		delta := int(math.Abs(float64(int(red>>8) - sample.red)))
		if sample.y == 30 {
			report.CenterError = max(report.CenterError, delta)
		}
		if sample.y == 8 {
			report.RingError = delta
		}
		if delta > 2 {
			t.Errorf("(%d,%d) red=%d want %d", sample.x, sample.y, red>>8, sample.red)
		}
	}
	return report
}

func readBorderCapture(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func checkCorners(t *testing.T, path string, nodes []*ui.Node) float64 {
	var worst float64
	img := readBorderCapture(t, path)
	var sum float64
	var count int
	for _, n := range nodes {
		b, r, w := n.Bounds, n.Style.Radius, n.Style.BorderWidth
		for _, cx := range []float64{b.X + r, b.X + b.W - r} {
			for _, cy := range []float64{b.Y + r, b.Y + b.H - r} {
				startSum, startCount := sum, count
				for y := int(cy-r) - 1; y <= int(cy+r)+1; y++ {
					for x := int(cx-r) - 1; x <= int(cx+r)+1; x++ {
						dx, dy := float64(x)+.5-cx, float64(y)+.5-cy
						if dx*(cx-b.X-b.W/2) <= 0 || dy*(cy-b.Y-b.H/2) <= 0 {
							continue
						}
						dist := math.Hypot(dx, dy)
						if dist < r-w-1 || dist > r+1 {
							continue
						}
						want := borderCoverage(dx, dy, r, w)
						red, _, _, _ := img.At(x, y).RGBA()
						sum += math.Abs(float64(65535-red)/(254*257) - want)
						count++
					}
				}
				// Allow rasterizer rounding but reject a single visibly
				// faceted corner even if the other three are accurate.
				if count == startCount {
					t.Fatal("empty corner")
				}
				worst = max(worst, (sum-startSum)/float64(count-startCount))
				if (sum-startSum)/float64(count-startCount) > .04 {
					t.Errorf("%s corner (%g,%g) exceeds coverage tolerance", path, cx, cy)
				}
			}
		}
	}
	if count == 0 {
		t.Fatal("empty sample")
	}
	t.Logf("%s corner MAE %.4f", filepath.Base(path), sum/float64(count))
	return worst
}

// Supersample the ideal annulus independently of mesh segmentation.
func borderCoverage(x, y, r, w float64) float64 {
	const steps = 32
	hits := 0
	for i := 0; i < steps; i++ {
		for j := 0; j < steps; j++ {
			d := math.Hypot(x+(float64(i)+.5)/steps-.5, y+(float64(j)+.5)/steps-.5)
			if d <= r && d >= r-w {
				hits++
			}
		}
	}
	return float64(hits) / (steps * steps)
}
