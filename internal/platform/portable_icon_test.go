//go:build !android && (linux || (windows && amd64))

package platform

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Maxiviper117/voa/internal/icons"
)

func TestPortableIconParity(t *testing.T) {
	w, a, e := OpenCPUFixture(128, 128)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	defer a.Close()
	var cache icons.MaskCache
	type row struct {
		Name          string
		Size          int
		MAE, Relative float64
		Max           int
	}
	var rows []row
	maxMAE, maxRel := 0.0, 0.0
	for _, name := range icons.Names() {
		for _, size := range []int{12, 16, 24, 36, 48, 72, 96} {
			m, e := cache.Get(name, size)
			if e != nil {
				t.Fatal(e)
			}
			ref, e := (desktopSceneFonts{a}).Icon(name, size)
			if e != nil {
				t.Fatal(e)
			}
			if m.Mask.W != ref.Mask.W || m.Mask.H != ref.Mask.H {
				t.Fatal(name, size, "dimensions")
			}
			var diff, ink float64
			peak := 0
			for i, v := range m.Mask.Alpha {
				d := int(math.Abs(float64(v) - float64(ref.Mask.Alpha[i])))
				diff += float64(d)
				ink += float64(ref.Mask.Alpha[i])
				peak = max(peak, d)
			}
			relative := diff / ink
			maxMAE = max(maxMAE, diff/float64(size*size)/255)
			maxRel = max(maxRel, relative)
			rows = append(rows, row{name, size, diff / float64(size*size) / 255, relative, peak})
			t.Logf("%s %d MAE %.4f relative %.4f peak %d", name, size, diff/float64(size*size)/255, relative, peak)
			if ink == 0 || relative > .06 || diff/float64(size*size)/255 > .012 {
				t.Errorf("portable icon differs from real SVG renderer: %s %d %.3f", name, size, relative)
			}
		}
	}
	if p := os.Getenv("VOA_ICON_PARITY_REPORT"); p != "" {
		b, e := json.MarshalIndent(struct {
			Cases         int
			MAE, Relative float64
			Rows          []row
		}{len(rows), maxMAE, maxRel, rows}, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(p, "icon-parity.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
