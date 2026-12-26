// Package icons provides the embedded outline icons and their portable coverage.
// The bounded decoder uses the Voa winding rasterizer, not a general SVG renderer.
package icons

import (
	"encoding/xml"
	"fmt"
	"image"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/rendergeo"
)

type point struct{ X, Y float64 }
type contour []point

// Names returns the stable list of supported embedded icons.
func Names() []string {
	names := make([]string, 0, len(packPaths))
	for name := range packPaths {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// MaskCache keeps immutable alpha-only masks keyed by asset and physical size.
// A retained frame can keep a mask alive after its cache entry is evicted.
type MaskCache struct {
	entries map[maskKey]*rendergeo.MaskEntry
	bytes   int
}
type maskKey struct {
	name string
	size int
}

// Get rasterizes an embedded icon at its physical pixel size. Unknown assets
// and unsupported SVG features fail explicitly rather than disappear.
func (c *MaskCache) Get(name string, size int) (*rendergeo.MaskEntry, error) {
	k := maskKey{name, size}
	if e := c.entries[k]; e != nil {
		return e, nil
	}
	mask, err := raster(SVG(name), size)
	if err != nil {
		return nil, fmt.Errorf("icon %q: %w", name, err)
	}
	e := &rendergeo.MaskEntry{Mask: mask}
	cost := mask.StorageBytes()
	if c.bytes+cost > 8<<20 || len(c.entries) >= 256 {
		clear(c.entries)
		c.bytes = 0
	}
	if cost <= 8<<20 {
		if c.entries == nil {
			c.entries = make(map[maskKey]*rendergeo.MaskEntry)
		}
		c.entries[k] = e
		c.bytes += cost
	}
	return e, nil
}

func attrs(e xml.StartElement, allowed string) (map[string]string, error) {
	m := map[string]string{}
	for _, a := range e.Attr {
		if a.Name.Space != "" || !strings.Contains(" "+allowed+" ", " "+a.Name.Local+" ") {
			return nil, fmt.Errorf("unsupported attribute %s", a.Name.Local)
		}
		if _, ok := m[a.Name.Local]; ok {
			return nil, fmt.Errorf("duplicate attribute")
		}
		m[a.Name.Local] = a.Value
	}
	return m, nil
}
func scalar(s string) (float64, error) {
	v, e := strconv.ParseFloat(s, 64)
	if e != nil || math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 4096 {
		return 0, fmt.Errorf("invalid coordinate %q", s)
	}
	return v, nil
}
func raster(src string, size int) (*ownraster.Mask, error) {
	if src == "" || len(src) > 16384 || size < 1 || size > 1024 {
		return nil, fmt.Errorf("invalid embedded SVG or mask size")
	}
	d := xml.NewDecoder(strings.NewReader(src))
	scale := float64(size) / 24
	var width float64
	var rootCap, rootJoin string
	depth, shapes := 0, 0
	closed := false
	alpha := make([]uint8, size*size)
	for {
		tok, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Space != "http://www.w3.org/2000/svg" || closed {
				return nil, fmt.Errorf("unsupported namespace or trailing element")
			}
			switch depth {
			case 0:
				if t.Name.Local != "svg" {
					return nil, fmt.Errorf("expected svg")
				}
				a, e := attrs(t, "xmlns fill viewBox stroke stroke-width stroke-linecap stroke-linejoin width height aria-hidden data-slot")
				if e != nil {
					return nil, e
				}
				if a["viewBox"] != "0 0 24 24" || a["fill"] != "none" || (a["stroke"] != "currentColor" && a["stroke"] != "black") {
					return nil, fmt.Errorf("unsupported viewBox or paint")
				}
				width, e = scalar(a["stroke-width"])
				if e != nil || width <= 0 || width > 24 {
					return nil, fmt.Errorf("invalid stroke width")
				}
				for _, key := range []string{"width", "height"} {
					if v := a[key]; v != "" && v != "24" {
						return nil, fmt.Errorf("unsupported intrinsic size")
					}
				}
				// Heroicons specifies cap/join on the path, Lucide on the root.
				cap, join := a["stroke-linecap"], a["stroke-linejoin"]
				if (cap != "" && cap != "round") || (join != "" && join != "round") {
					return nil, fmt.Errorf("unsupported stroke style")
				}
				// Normalize absent root styles only when each child explicitly opts in.
				rootCap, rootJoin = cap, join
			case 1:
				var cs []contour
				switch t.Name.Local {
				case "path":
					a, e := attrs(t, "d stroke-linecap stroke-linejoin")
					if e != nil {
						return nil, e
					}
					cap, join := a["stroke-linecap"], a["stroke-linejoin"]
					if cap == "" {
						cap = rootCap
					}
					if join == "" {
						join = rootJoin
					}
					if cap != "round" || join != "round" {
						return nil, fmt.Errorf("unsupported stroke style")
					}
					cs, e = decodePath(a["d"], scale)
					if e != nil {
						return nil, e
					}
				case "circle":
					a, e := attrs(t, "cx cy r")
					if e != nil {
						return nil, e
					}
					if rootCap != "round" || rootJoin != "round" {
						return nil, fmt.Errorf("unsupported circle style")
					}
					x, ex := scalar(a["cx"])
					y, ey := scalar(a["cy"])
					r, er := scalar(a["r"])
					if ex != nil || ey != nil || er != nil || r <= 0 || r > 24 {
						return nil, fmt.Errorf("invalid circle")
					}
					cs = []contour{ellipse(point{x, y}, r, r, 0, 0, 2*math.Pi, scale)}
				default:
					return nil, fmt.Errorf("unsupported element %s", t.Name.Local)
				}
				shapes++
				if shapes > 16 {
					return nil, fmt.Errorf("too many shapes")
				}
				var p ownraster.Path
				for _, c := range cs {
					for i := 1; i < len(c); i++ {
						capsule(&p, c[i-1], c[i], width*.5, scale)
					}
				}
				m := p.PathMask(image.Rect(0, 0, size, size), ownraster.NonZero)
				// SVG paints sibling shapes source-over; all capsules within one shape
				// share a nonzero winding union (no seams or repeated alpha).
				for i, a := range m.Alpha {
					alpha[i] = uint8(int(a) + (int(alpha[i])*(255-int(a))+127)/255)
				}
			default:
				return nil, fmt.Errorf("nested SVG shapes unsupported")
			}
			depth++
		case xml.EndElement:
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("unbalanced SVG")
			}
			if depth == 0 {
				closed = true
			}
		case xml.CharData:
			if strings.TrimSpace(string(t)) != "" {
				return nil, fmt.Errorf("unsupported text")
			}
		default:
			return nil, fmt.Errorf("unsupported SVG token")
		}
	}
	if !closed || depth != 0 || shapes == 0 {
		return nil, fmt.Errorf("incomplete SVG")
	}
	return ownraster.NewMask(size, size, alpha), nil
}

// lexer accepts SVG's compact sign-separated decimals; only the outline
// commands present in the embedded assets are admitted.
type lexer struct {
	s string
	i int
}

func (l *lexer) space() {
	for l.i < len(l.s) && strings.ContainsRune(" ,\n\r\t", rune(l.s[l.i])) {
		l.i++
	}
}
func (l *lexer) number() (float64, error) {
	l.space()
	start := l.i
	if l.i < len(l.s) && (l.s[l.i] == '+' || l.s[l.i] == '-') {
		l.i++
	}
	digits := 0
	for l.i < len(l.s) && l.s[l.i] >= '0' && l.s[l.i] <= '9' {
		l.i++
		digits++
	}
	if l.i < len(l.s) && l.s[l.i] == '.' {
		l.i++
		for l.i < len(l.s) && l.s[l.i] >= '0' && l.s[l.i] <= '9' {
			l.i++
			digits++
		}
	}
	if digits == 0 {
		return 0, fmt.Errorf("missing path number")
	}
	return scalar(l.s[start:l.i])
}
func (l *lexer) flag() (float64, error) {
	l.space()
	if l.i == len(l.s) || (l.s[l.i] != '0' && l.s[l.i] != '1') {
		return 0, fmt.Errorf("invalid arc flag")
	}
	v := float64(l.s[l.i] - '0')
	l.i++
	return v, nil
}

func decodePath(s string, scale float64) ([]contour, error) {
	if len(s) == 0 || len(s) > 8192 {
		return nil, fmt.Errorf("invalid path")
	}
	l := lexer{s: s}
	var out []contour
	var c contour
	var cur, start point
	var cmd byte
	flush := func() {
		if len(c) > 1 {
			out = append(out, c)
		}
		c = nil
	}
	for count := 0; ; count++ {
		l.space()
		if l.i == len(s) {
			break
		}
		if count >= 512 {
			return nil, fmt.Errorf("path too complex")
		}
		ch := s[l.i]
		if ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' {
			cmd = ch
			l.i++
		}
		if cmd == 0 {
			return nil, fmt.Errorf("missing path command")
		}
		rel := cmd >= 'a' && cmd <= 'z'
		upper := cmd
		if rel {
			upper -= 32
		}
		if count == 0 && upper != 'M' {
			return nil, fmt.Errorf("path must start with move")
		}
		if upper == 'Z' {
			if len(c) == 0 {
				return nil, fmt.Errorf("close without contour")
			}
			c = append(c, start)
			cur = start
			flush()
			cmd = 0
			continue
		}
		n := 0
		switch upper {
		case 'M', 'L':
			n = 2
		case 'H', 'V':
			n = 1
		case 'A':
			n = 7
		default:
			return nil, fmt.Errorf("unsupported path command %c", cmd)
		}
		var a [7]float64
		for i := 0; i < n; i++ {
			var e error
			if upper == 'A' && (i == 3 || i == 4) {
				a[i], e = l.flag()
			} else {
				a[i], e = l.number()
			}
			if e != nil {
				return nil, e
			}
		}
		if upper != 'M' && len(c) == 0 {
			c = append(c, cur)
			start = cur
		}
		if upper == 'M' || upper == 'L' {
			p := point{a[0], a[1]}
			if rel {
				p.X += cur.X
				p.Y += cur.Y
			}
			if upper == 'M' {
				flush()
				start = p
				if rel {
					cmd = 'l'
				} else {
					cmd = 'L'
				}
			}
			cur = p
			c = append(c, p)
		} else if upper == 'H' || upper == 'V' {
			if upper == 'H' {
				if rel {
					cur.X += a[0]
				} else {
					cur.X = a[0]
				}
			} else {
				if rel {
					cur.Y += a[0]
				} else {
					cur.Y = a[0]
				}
			}
			c = append(c, cur)
		} else {
			end := point{a[5], a[6]}
			if rel {
				end.X += cur.X
				end.Y += cur.Y
			}
			if a[0] < 0 || a[1] < 0 || a[0] > 48 || a[1] > 48 {
				return nil, fmt.Errorf("unsupported arc radii")
			}
			c = append(c, arc(cur, end, a[0], a[1], a[2], a[3] == 1, a[4] == 1, scale)...)
			cur = end
		}
		if math.Abs(cur.X) > 96 || math.Abs(cur.Y) > 96 || len(c) > 8192 {
			return nil, fmt.Errorf("path bounds exceeded")
		}
	}
	flush()
	if len(out) == 0 {
		return nil, fmt.Errorf("empty path")
	}
	return out, nil
}

// Elliptical arc endpoint to center conversion, SVG 2 implementation notes.
func arc(a, b point, rx, ry, deg float64, large, sweep bool, scale float64) contour {
	if a == b {
		return nil
	}
	if rx == 0 || ry == 0 {
		return contour{b}
	}
	phi := math.Mod(deg, 360) * math.Pi / 180
	sn, cs := math.Sincos(phi)
	dx, dy := (a.X-b.X)/2, (a.Y-b.Y)/2
	x, y := cs*dx+sn*dy, -sn*dx+cs*dy
	q := x*x/(rx*rx) + y*y/(ry*ry)
	if q > 1 {
		factor := math.Sqrt(q)
		rx *= factor
		ry *= factor
	}
	k := math.Sqrt(math.Max(0, (rx*rx*ry*ry-rx*rx*y*y-ry*ry*x*x)/(rx*rx*y*y+ry*ry*x*x)))
	if large == sweep {
		k = -k
	}
	xp, yp := k*rx*y/ry, -k*ry*x/rx
	center := point{cs*xp - sn*yp + (a.X+b.X)/2, sn*xp + cs*yp + (a.Y+b.Y)/2}
	t0 := math.Atan2((y-yp)/ry, (x-xp)/rx)
	t1 := math.Atan2((-y-yp)/ry, (-x-xp)/rx)
	delta := t1 - t0
	if sweep && delta < 0 {
		delta += 2 * math.Pi
	}
	if !sweep && delta > 0 {
		delta -= 2 * math.Pi
	}
	out := ellipse(center, rx, ry, phi, t0, delta, scale)
	out = out[1:]
	out[len(out)-1] = b
	return out
}
func divisions(radius, angle float64) int {
	// Bound sagitta to .015 physical pixel; cap for bounded trusted assets.
	step := 2 * math.Acos(math.Max(-1, 1-.015/math.Max(.015, radius)))
	return max(2, min(2048, int(math.Ceil(math.Abs(angle)/step))))
}
func ellipse(center point, rx, ry, phi, start, delta, scale float64) contour {
	n := divisions(max(rx, ry)*scale, delta)
	out := make(contour, n+1)
	sn, cs := math.Sincos(phi)
	for i := range out {
		s, c := math.Sincos(start + delta*float64(i)/float64(n))
		out[i] = point{center.X + cs*rx*c - sn*ry*s, center.Y + sn*rx*c + cs*ry*s}
	}
	return out
}
func capsule(p *ownraster.Path, a, b point, r, scale float64) {
	if a == b {
		return
	}
	theta := math.Atan2(b.Y-a.Y, b.X-a.X)
	// All contours have the same winding, irrespective of path direction.
	n := divisions(r*scale, math.Pi)
	for end, center := range []point{b, a} {
		for i := 0; i <= n; i++ {
			angle := theta - math.Pi/2 + float64(end)*math.Pi + float64(i)*math.Pi/float64(n)
			sn, cs := math.Sincos(angle)
			x, y := (center.X+r*cs)*scale, (center.Y+r*sn)*scale
			if end == 0 && i == 0 {
				p.MoveTo(x, y)
			} else {
				p.LineTo(x, y)
			}
		}
	}
	p.Close()
}
