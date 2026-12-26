//go:build !android && (linux || (windows && amd64))

package platform

import (
	"encoding/json"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"os"
	"path/filepath"
	"testing"
)

func TestPortableGeometryABI(t *testing.T) {
	v := []rendergeo.Vertex{rendergeo.New(1.25, -2.5, .125, .75, 0x123456), rendergeo.New(-8.5, 4.75, .4, .6, 0xffcc88)}
	v[0].Color.A = rendergeo.FromByte(73)
	i := []rendergeo.Index{0, -1}
	if !geometryABIProbe(v, i) {
		t.Fatal("native ABI view differs")
	}
	report := map[string]int{"Exact": 1, "NoCopy": 1, "VertexBytes": int(goVertexSize), "IndexBytes": int(goIndexSize)}
	if dir := os.Getenv("VOA_GEOMETRY_ABI_REPORT"); dir != "" {
		data, e := json.Marshal(report)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "geometry-abi.json"), data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("%+v", report)
}
