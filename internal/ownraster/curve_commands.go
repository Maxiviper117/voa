package ownraster

import (
	"fmt"
	"image"
	"math"
)

// CurveVerb describes one immutable, device-space vector command.
type CurveVerb uint8

const (
	// CurveMove begins a contour.
	CurveMove CurveVerb = iota
	// CurveLine adds a line.
	CurveLine
	// CurveQuad uses A as control and B as endpoint.
	CurveQuad
	// CurveCubic uses A/B as controls and C as endpoint.
	CurveCubic
	// CurveClose closes a contour.
	CurveClose
)

// CurveCommand holds a small, typed authored path command.
type CurveCommand struct {
	Verb    CurveVerb
	A, B, C Point
}

// CurveDraw supplies unflattened, immutable path commands and paint. Commands
// must remain immutable for the synchronous RenderCurves call.
type CurveDraw struct {
	Commands []CurveCommand
	Rule     FillRule
	Color    uint32
	Opacity  uint8
}

func flattenCommands(p *Path, commands []CurveCommand) {
	p.edges = p.edges[:0]
	p.open = false
	for _, c := range commands {
		switch c.Verb {
		case CurveMove:
			p.MoveTo(c.A.X, c.A.Y)
		case CurveLine:
			p.LineTo(c.A.X, c.A.Y)
		case CurveQuad:
			p.QuadTo(c.A.X, c.A.Y, c.B.X, c.B.Y)
		case CurveCubic:
			p.CubicTo(c.A.X, c.A.Y, c.B.X, c.B.Y, c.C.X, c.C.Y)
		case CurveClose:
			p.Close()
		}
	}
	p.Close()
}

func pathBounds(p *Path, w, h int) image.Rectangle {
	if len(p.edges) == 0 {
		return image.Rectangle{}
	}
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, e := range p.edges {
		x0 = min(x0, e.A.X, e.B.X)
		y0 = min(y0, e.A.Y, e.B.Y)
		x1 = max(x1, e.A.X, e.B.X)
		y1 = max(y1, e.A.Y, e.B.Y)
	}
	// Clip in floating space before converting to avoid out-of-range integers.
	return image.Rect(int(max(0, min(float64(w), math.Floor(x0)))), int(max(0, min(float64(h), math.Floor(y0)))), int(max(0, min(float64(w), math.Ceil(x1)))), int(max(0, min(float64(h), math.Ceil(y1)))))
}

func validateCurves(ops []CurveDraw) error {
	for _, op := range ops {
		for _, c := range op.Commands {
			if c.Verb > CurveClose {
				return fmt.Errorf("invalid curve command")
			}
			n := 1
			switch c.Verb {
			case CurveClose:
				n = 0
			case CurveQuad:
				n = 2
			case CurveCubic:
				n = 3
			}
			points := [3]Point{c.A, c.B, c.C}
			for _, p := range points[:n] {
				if math.IsNaN(p.X) || math.IsNaN(p.Y) || math.IsInf(p.X, 0) || math.IsInf(p.Y, 0) || math.Abs(p.X) > 1e9 || math.Abs(p.Y) > 1e9 {
					return fmt.Errorf("invalid curve point")
				}
			}
		}
	}
	return nil
}
