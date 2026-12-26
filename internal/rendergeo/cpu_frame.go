package rendergeo

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/scene"
	"image"
	"math"
	"slices"
)

// MaskEntry holds an immutable raster mask and its text rendering metadata.
// Both the prepared geometry and retained display list may reference it.
type MaskEntry struct {
	Mask  *ownraster.Mask
	Glyph bool
	PPEM  float64
}

// MaskRef maps one textured quad to a retained, cropped CPU mask.
type MaskRef struct {
	Entry *MaskEntry
	Src   ownraster.Rect
}

// CPUFrame owns the production quad decoder, masks and retained static/motion
// canvas. All operations run on one render owner. Native window adapters only
// submit its completed pixel surface and damage.
type CPUFrame struct {
	canvas         *ownraster.RetainedCanvas
	static         *ownraster.DisplayList
	staticNodes    []*scene.Node
	movingVertices []Vertex
	refs, lastRefs []MaskRef
	spans          []ownraster.PixelSpan
}

// NewCPUFrame allocates the retained frame surface.
func NewCPUFrame(w, h int) (*CPUFrame, error) {
	c, e := ownraster.NewRetainedCanvas(w, h)
	if e != nil {
		return nil, e
	}
	return &CPUFrame{canvas: c}, nil
}

// Canvas exposes the owned retained canvas for frame begin/render and presentation.
func (f *CPUFrame) Canvas() *ownraster.RetainedCanvas { return f.canvas }

// Resize replaces the drawable, invalidating the cached static display list.
func (f *CPUFrame) Resize(w, h int) error {
	c, e := ownraster.NewRetainedCanvas(w, h)
	if e != nil {
		return e
	}
	f.canvas = c
	f.InvalidateStatic()
	return nil
}

// InvalidateStatic drops the prepared static list, not immutable masks.
func (f *CPUFrame) InvalidateStatic() {
	f.static = nil
	clear(f.staticNodes)
	f.staticNodes = f.staticNodes[:0]
}

// ResetRefs starts a new prepared mask stream. Previously frozen lists still
// retain immutable masks via their own references.
func (f *CPUFrame) ResetRefs() { clear(f.refs); f.refs = f.refs[:0]; f.InvalidateStatic() }

// Register maps a prepared textured quad's first vertex to its mask.
func (f *CPUFrame) Register(base int, entry *MaskEntry, src ownraster.Rect) bool {
	if base < 0 || base%4 != 0 || entry == nil || entry.Mask == nil {
		return false
	}
	i := base / 4
	if len(f.refs) <= i {
		f.refs = append(f.refs, make([]MaskRef, i+1-len(f.refs))...)
	}
	f.refs[i] = MaskRef{Entry: entry, Src: src}
	return true
}

// References snapshots references for diagnostic/acceptance inspection.
func (f *CPUFrame) References() []MaskRef { return slices.Clone(f.refs) }

// SameRefs reports whether the prepared masks match the last presented set.
func (f *CPUFrame) SameRefs() bool { return slices.Equal(f.refs, f.lastRefs) }

// RememberRefs acknowledges the currently prepared masks after presentation.
func (f *CPUFrame) RememberRefs() { clear(f.lastRefs); f.lastRefs = append(f.lastRefs[:0], f.refs...) }

func point(v Vertex) ownraster.Point {
	return ownraster.Point{X: float64(v.Position.X), Y: float64(v.Position.Y)}
}

// Draw decodes one complete prepared geometry stream.
func (f *CPUFrame) Draw(texture bool, vertices []Vertex, indices []Index) error {
	return f.DrawRange(texture, vertices, indices, 0)
}

// DrawRange decodes a moving subrange, whose indices address the original
// prepared stream. Each coverage run is grouped by the original shape ID.
func (f *CPUFrame) DrawRange(texture bool, vertices []Vertex, indices []Index, offset int) error {
	if len(indices)%6 != 0 || offset < 0 {
		return fmt.Errorf("own CPU expected quad geometry")
	}
	f.spans = f.spans[:0]
	var group float32
	flush := func() {
		if len(f.spans) > 0 {
			f.canvas.AddSpans(f.spans)
			f.spans = f.spans[:0]
		}
	}
	for i := 0; i < len(indices); i += 6 {
		globalBase := int(indices[i])
		base := globalBase - offset
		if globalBase < 0 || base < 0 || base+3 >= len(vertices) {
			return fmt.Errorf("own CPU invalid quad index")
		}
		if int(indices[i+1]) != globalBase+1 || int(indices[i+2]) != globalBase+2 || indices[i+3] != indices[i] || int(indices[i+4]) != globalBase+2 || int(indices[i+5]) != globalBase+3 {
			return fmt.Errorf("own CPU received non-quad geometry")
		}
		v0, v1, v3 := vertices[base], vertices[base+1], vertices[base+3]
		color, alpha := v0.RGB(), Byte(v0.Color.A)
		if alpha == 0 {
			continue
		}
		if texture {
			if globalBase%4 != 0 || globalBase/4 >= len(f.refs) || f.refs[globalBase/4].Entry == nil {
				return fmt.Errorf("own CPU missing retained mask")
			}
			ref := f.refs[globalBase/4]
			if e := f.canvas.AddMask(ownraster.MaskPaint{Mask: ref.Entry.Mask, Src: ref.Src, P0: point(v0), P1: point(v1), P3: point(v3), Color: color, Opacity: alpha, Glyph: ref.Entry.Glyph, PPEM: ref.Entry.PPEM}); e != nil {
				return e
			}
			continue
		}
		x0, y0, x1, y1 := float64(v0.Position.X), float64(v0.Position.Y), float64(v1.Position.X), float64(v3.Position.Y)
		if x0 != math.Trunc(x0) || y0 != math.Trunc(y0) || x1 != math.Trunc(x1) || y1 != math.Trunc(y1) || v1.Position.Y != v0.Position.Y || v3.Position.X != v0.Position.X {
			return fmt.Errorf("own CPU received non-device-aligned coverage run")
		}
		if len(f.spans) > 0 && group != v0.TexCoord.X {
			flush()
		}
		group = v0.TexCoord.X
		f.spans = append(f.spans, ownraster.PixelSpan{Rect: image.Rect(int(x0), int(y0), int(x1), int(y1)), Color: color, Alpha: alpha})
	}
	flush()
	return nil
}

// Reraster supplies re-integrated shape coverage for fractional moving layers.
// The callback's returned streams are borrowed for the duration of Draw.
type Reraster func(LayerPose) ([]Vertex, []Index, bool)

// DrawMotion builds the same frozen static display list and per-layer moving
// shape/text composition used by desktop's retained CPU renderer.
func (f *CPUFrame) DrawMotion(poses []LayerPose, solids, text []Span, solid []Vertex, solidIndices []Index, texture []Vertex, texturedIndices []Index, reraster Reraster) (int, error) {
	if e := validateLayers(poses, solids, text, len(solid), len(solidIndices), len(texture), len(texturedIndices)); e != nil {
		return 0, e
	}
	f.canvas.Begin()
	matches := f.static != nil && len(f.staticNodes) == len(poses)
	if matches {
		for i, p := range poses {
			if f.staticNodes[i] != p.Node {
				matches = false
				break
			}
		}
	}
	if !matches {
		f.InvalidateStatic()
		if e := f.Draw(false, solid, StaticIndices(solidIndices, solids)); e != nil {
			return 0, e
		}
		if e := f.Draw(true, texture, StaticIndices(texturedIndices, text)); e != nil {
			return 0, e
		}
		f.static = f.canvas.Freeze()
		for _, p := range poses {
			f.staticNodes = append(f.staticNodes, p.Node)
		}
		f.canvas.Begin()
	}
	f.canvas.AppendFrozen(f.static)
	calls := 2
	for i, p := range poses {
		r, t := solids[i], text[i]
		var v []Vertex
		var indices []Index
		var precise bool
		if reraster != nil {
			v, indices, precise = reraster(p)
		}
		if precise {
			if e := f.Draw(false, v, indices); e != nil {
				return 0, e
			}
		} else if r.End > r.Start {
			f.movingVertices = append(f.movingVertices[:0], solid[r.Start:r.End]...)
			ApplyPose(f.movingVertices, Span{End: len(f.movingVertices)}, p)
			if e := f.DrawRange(false, f.movingVertices, solidIndices[r.IndexStart:r.IndexEnd], r.Start); e != nil {
				return 0, e
			}
		}
		if t.End > t.Start {
			f.movingVertices = append(f.movingVertices[:0], texture[t.Start:t.End]...)
			ApplyPose(f.movingVertices, Span{End: len(f.movingVertices)}, p)
			if e := f.DrawRange(true, f.movingVertices, texturedIndices[t.IndexStart:t.IndexEnd], t.Start); e != nil {
				return 0, e
			}
		}
		calls += 2
	}
	return calls, nil
}
