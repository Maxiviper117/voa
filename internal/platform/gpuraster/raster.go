// Package gpuraster implements an experimental compute-native authored-path
// painter. It uploads commands and conservative tile membership, evaluates
// path flattening, winding/coverage and source-over on the GL compute device,
// and keeps the output in a device texture.
package gpuraster

import (
	"errors"
	"fmt"
	"math"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

// ErrUnavailable identifies a host without a supported compute context.
var ErrUnavailable = errors.New("GPU compute context unavailable")

// command mirrors the shader std430 Command (64 bytes).
type command struct {
	A, B, C ownraster.Point
	Verb    uint32
	Pad     [3]uint32
}

// packedDraw mirrors the shader std430 Draw (48 bytes).
type packedDraw struct {
	Offset, Count, RuleOpacity, Color uint32
	X0, Y0, X1, Y1                    int32
	RowOffset, RowCount               uint32
	Pad                               [2]uint32
}

// tile mirrors the shader std430 uvec2.
type tile struct{ Offset, Count uint32 }

type scene struct {
	commands          []command
	draws             []packedDraw
	tiles             []tile
	indices           []uint32
	cursor            []uint32
	rowCount, maxRows uint32
}

// Stats describes the geometry transfer, not the GPU scratch/output storage.
type Stats struct {
	Commands, Shapes, TileReferences, UploadBytes int
}

func pack(s *scene, w, h int, ops []ownraster.CurveDraw) (Stats, error) {
	s.commands = s.commands[:0]
	s.draws = s.draws[:0]
	s.rowCount, s.maxRows = 0, 0
	cols, rows := (w+7)/8, (h+7)/8
	n := cols * rows
	if cap(s.tiles) < n {
		s.tiles = make([]tile, n)
		s.cursor = make([]uint32, n)
	} else {
		s.tiles = s.tiles[:n]
		s.cursor = s.cursor[:n]
		clear(s.tiles)
	}
	for _, op := range ops {
		if op.Rule != ownraster.NonZero && op.Rule != ownraster.EvenOdd {
			return Stats{}, fmt.Errorf("invalid GPU fill rule")
		}
		if len(op.Commands) == 0 || op.Opacity == 0 {
			continue
		}
		d := packedDraw{Offset: uint32(len(s.commands)), Count: uint32(len(op.Commands)), RuleOpacity: uint32(op.Rule) | uint32(op.Opacity)<<8, Color: op.Color}
		x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		opened := false
		for _, c := range op.Commands {
			points := 1
			switch c.Verb {
			case ownraster.CurveMove:
				opened = true
			case ownraster.CurveLine:
				if !opened {
					return Stats{}, fmt.Errorf("line requires active contour")
				}
			case ownraster.CurveQuad:
				if !opened {
					return Stats{}, fmt.Errorf("quadratic requires active contour")
				}
				points = 2
			case ownraster.CurveCubic:
				if !opened {
					return Stats{}, fmt.Errorf("cubic requires active contour")
				}
				points = 3
			case ownraster.CurveClose:
				opened = false
				points = 0
			default:
				return Stats{}, fmt.Errorf("invalid GPU curve command")
			}
			pp := [3]ownraster.Point{c.A, c.B, c.C}
			for _, p := range pp[:points] {
				if math.IsNaN(p.X) || math.IsNaN(p.Y) || math.IsInf(p.X, 0) || math.IsInf(p.Y, 0) || math.Abs(p.X) > 1e9 || math.Abs(p.Y) > 1e9 {
					return Stats{}, fmt.Errorf("invalid GPU curve coordinate")
				}
				x0, y0, x1, y1 = min(x0, p.X), min(y0, p.Y), max(x1, p.X), max(y1, p.Y)
			}
			s.commands = append(s.commands, command{A: c.A, B: c.B, C: c.C, Verb: uint32(c.Verb)})
		}
		if math.IsInf(x0, 1) {
			s.commands = s.commands[:int(d.Offset)]
			continue
		}
		d.X0, d.Y0 = int32(max(0, min(float64(w), math.Floor(x0)))), int32(max(0, min(float64(h), math.Floor(y0))))
		d.X1, d.Y1 = int32(max(0, min(float64(w), math.Ceil(x1)))), int32(max(0, min(float64(h), math.Ceil(y1))))
		if d.X0 >= d.X1 || d.Y0 >= d.Y1 {
			s.commands = s.commands[:int(d.Offset)]
			continue
		}
		d.RowOffset = s.rowCount
		d.RowCount = uint32(d.Y1-d.Y0) * 8
		if uint64(s.rowCount)+uint64(d.RowCount) > math.MaxUint32 {
			return Stats{}, fmt.Errorf("GPU row budget exhausted")
		}
		s.rowCount += d.RowCount
		s.maxRows = max(s.maxRows, d.RowCount)
		s.draws = append(s.draws, d)
	}
	for _, d := range s.draws {
		for y := int(d.Y0) / 8; y < int(d.Y1+7)/8; y++ {
			for x := int(d.X0) / 8; x < int(d.X1+7)/8; x++ {
				s.tiles[y*cols+x].Count++
			}
		}
	}
	total := uint64(0)
	for i := range s.tiles {
		if total+uint64(s.tiles[i].Count) > math.MaxUint32 {
			return Stats{}, fmt.Errorf("GPU tile reference budget exhausted")
		}
		s.tiles[i].Offset = uint32(total)
		s.cursor[i] = uint32(total)
		total += uint64(s.tiles[i].Count)
	}
	// A conservative host limit prevents pathological scenes allocating
	// gigabytes of tile references before checking the driver's block limit.
	if total > 32*1024*1024 {
		return Stats{}, fmt.Errorf("GPU tile reference budget exhausted")
	}
	if uint64(cap(s.indices)) < total {
		s.indices = make([]uint32, total)
	} else {
		s.indices = s.indices[:total]
	}
	for id, d := range s.draws {
		for y := int(d.Y0) / 8; y < int(d.Y1+7)/8; y++ {
			for x := int(d.X0) / 8; x < int(d.X1+7)/8; x++ {
				t := y*cols + x
				s.indices[s.cursor[t]] = uint32(id)
				s.cursor[t]++
			}
		}
	}
	// These byte counts are exact std430 sizes. Include the 8-byte device status reset.
	bytes := len(s.commands)*64 + len(s.draws)*48 + len(s.tiles)*8 + len(s.indices)*4 + 8
	return Stats{len(s.commands), len(s.draws), len(s.indices), bytes}, nil
}
