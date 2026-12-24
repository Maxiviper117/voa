package style

import (
	"math"
	"testing"
)

func TestVariableFontSettings(t *testing.T) {
	s := Style{Size: 13.5}
	a, e := s.WithVariableFont("Voa Probe", FontAxis{"wght", 400}, FontAxis{"wdth", 75})
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.WithVariableFont("Voa Probe", FontAxis{"wdth", 75}, FontAxis{"wght", 400})
	if e != nil || a != b || a.FontVariations != "wdth=75,wght=400" || a.Size != 13.5 {
		t.Fatal(a, b, e)
	}
	for _, v := range [][]FontAxis{{{"wght", 400}, {"wght", 500}}, {{"wgh", 500}}, {{"bad!", 12}}, {{"wght", math.NaN()}}} {
		if _, e := s.WithVariableFont("Voa Probe", v...); e == nil {
			t.Fatal("accepted invalid axes", v)
		}
	}
}
