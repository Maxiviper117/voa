package style

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// FontAxis specifies one OpenType variation axis and its value in font units.
type FontAxis struct {
	Tag   string
	Value float64
}

// WithVariableFont returns a style that requests the installed family and
// variation axes. The native atlas and own painter itemize this font; axis
// availability and the final value range depend on the chosen installed face.
// Settings are canonicalized so equivalent axis lists share a glyph/run cache.
func (s Style) WithVariableFont(family string, axes ...FontAxis) (Style, error) {
	family = strings.TrimSpace(family)
	if family == "" || len(family) > 256 || strings.ContainsRune(family, 0) {
		return Style{}, fmt.Errorf("font family must not be empty")
	}
	if len(axes) > 64 {
		return Style{}, fmt.Errorf("too many font axes")
	}
	sorted := slices.Clone(axes)
	slices.SortFunc(sorted, func(a, b FontAxis) int { return strings.Compare(a.Tag, b.Tag) })
	items := make([]string, len(sorted))
	for i, a := range sorted {
		if len(a.Tag) != 4 || !validAxisTag(a.Tag) || math.IsNaN(a.Value) || math.IsInf(a.Value, 0) {
			return Style{}, fmt.Errorf("invalid font axis %q", a.Tag)
		}
		if i > 0 && sorted[i-1].Tag == a.Tag {
			return Style{}, fmt.Errorf("duplicate font axis %q", a.Tag)
		}
		v := a.Value
		if v == 0 {
			v = 0
		} // canonicalize negative zero
		items[i] = a.Tag + "=" + strconv.FormatFloat(v, 'g', -1, 64)
	}
	s.FontFamily = family
	s.FontVariations = strings.Join(items, ",")
	return s, nil
}
func validAxisTag(s string) bool {
	for _, c := range s {
		if c < 'A' || c > 'Z' {
			if c < 'a' || c > 'z' {
				if c < '0' || c > '9' {
					return false
				}
			}
		}
	}
	return true
}

// FontSelection is the comparable font projection for a model-backed control.
// Variations uses the canonical format produced by WithVariableFont.
type FontSelection struct {
	Family, Variations string
}

// FontAxisRejection means the native provider could not prove every explicitly
// requested variation axis on the selected faces. It does not contain the text.
type FontAxisRejection struct {
	Family, Variations string
}

func (e *FontAxisRejection) Error() string {
	return fmt.Sprintf("native font family %q could not prove requested axes %q", e.Family, e.Variations)
}
