package rendergeo

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
	"image"
	"math"
)

// TextRun is the native font provider's shaped metrics, caret map and
// immutable mask iterator. A provider may borrow its own renderer-thread
// resources until the next Shape call; consumers visit the run immediately.
type TextRun struct {
	Width, Height, BaselineOffset float64
	CaretX                        func(int) float64
	Masks                         func(x, baseline float64, emit func(*MaskEntry, float64, float64) error) error
}

// SceneFonts supplies glyph and icon coverage only. The renderer owns all
// scene layout, color, clipping, transforms and native presentation.
type SceneFonts interface {
	Shape(style.Style, string) (TextRun, error)
	Icon(string, int) (*MaskEntry, error)
}

// CPUScene prepares the normal Voa scene into the same production shape,
// glyph quad and retained CPU frame machinery as the desktop renderer.
// It is confined to the native render owner, not the model actor.
type CPUScene struct {
	frame                     *CPUFrame
	fonts                     SceneFonts
	encoder                   ShapeEncoder
	solid, texture            []Vertex
	si, ti                    []Index
	solids, texts             map[*scene.Node]Span
	motionV                   []Vertex
	motionI                   []Index
	motionPoses               []LayerPose
	motionSolids, motionTexts []Span
	ready                     bool
	scale                     float64
}

// NewCPUScene binds one font provider lifetime to the owned framebuffer.
func NewCPUScene(w, h int, fonts SceneFonts) (*CPUScene, error) {
	if fonts == nil {
		return nil, fmt.Errorf("missing scene font provider")
	}
	frame, e := NewCPUFrame(w, h)
	if e != nil {
		return nil, e
	}
	return &CPUScene{frame: frame, fonts: fonts, solids: map[*scene.Node]Span{}, texts: map[*scene.Node]Span{}}, nil
}

// Frame is the shared retained frame, including completed surface and damage.
func (s *CPUScene) Frame() *CPUFrame { return s.frame }

// Resize invalidates prepared geometry when the native drawable changes.
func (s *CPUScene) Resize(w, h int) error {
	if e := s.frame.Resize(w, h); e != nil {
		return e
	}
	s.ready = false
	return nil
}
func (s *CPUScene) viewport() image.Rectangle {
	f := s.frame.Canvas().Surface
	return image.Rect(0, 0, f.W, f.H)
}

// Prepare lays out the actual retained scene, with the authored logical
// styles restored even when native font shaping or mask rasterization fails.
func (s *CPUScene) Prepare(root *scene.Node, scale float64) error {
	s.ready = false
	if root == nil || !(scale >= .5 && scale <= 8) {
		return fmt.Errorf("invalid CPU scene")
	}
	s.scale = scale
	defer WithScaledStyles(root, scale)()
	if e := MeasureTree(root, scale, func(st style.Style, label string) (float64, float64, error) {
		r, e := s.fonts.Shape(st, label)
		return r.Width, r.Height, e
	}); e != nil {
		return e
	}
	v := s.viewport()
	root.Layout(scene.Rect{W: float64(v.Dx()), H: float64(v.Dy())})
	s.solid, s.si = s.solid[:0], s.si[:0]
	s.texture, s.ti = s.texture[:0], s.ti[:0]
	clear(s.solids)
	clear(s.texts)
	s.encoder.Reset()
	s.frame.ResetRefs()
	if e := s.shapes(root, nil, true); e != nil {
		return e
	}
	if e := s.contents(root); e != nil {
		return e
	}
	s.ready = true
	return nil
}
func (s *CPUScene) shapes(n *scene.Node, p *LayerPose, alreadyScaled bool) error {
	first, firstI := len(s.solid), len(s.si)
	st := n.Style
	if !alreadyScaled {
		st = ScaleStyle(st, s.scale)
	}
	var storage [5]Shape
	shapes := BaseShapes(storage[:0], n.Bounds, st)
	if n.Kind == "input" && n.Caret >= 0 {
		d := n.TextPresentation()
		run, e := s.fonts.Shape(st, d.Text)
		if e != nil {
			return e
		}
		shapes = EditorShapes(shapes, n.Bounds, st, d, s.scale, run.CaretX)
	}
	for _, shape := range shapes {
		s.solid, s.si = s.encoder.Append(s.solid, s.si, shape, s.viewport(), n.Clip, p, false)
	}
	for _, c := range n.Children {
		if e := s.shapes(c, p, alreadyScaled); e != nil {
			return e
		}
	}
	if alreadyScaled {
		s.solids[n] = Span{first, len(s.solid), firstI, len(s.si)}
	}
	return nil
}
func (s *CPUScene) contents(n *scene.Node) error {
	first, firstI := len(s.texture), len(s.ti)
	b, st := n.Bounds, n.Style
	clip := PaintClip(n)
	emit := func(entry *MaskEntry, x, y float64) error {
		if entry == nil || entry.Mask == nil {
			return nil
		}
		q, ok := CropMask(entry.Mask.W, entry.Mask.H, x, y, clip)
		if !ok {
			return nil
		}
		if !s.frame.Register(len(s.texture), entry, q.Src) {
			return fmt.Errorf("invalid prepared mask reference")
		}
		s.texture, s.ti = AppendQuad(s.texture, s.ti, q.Left, q.Top, q.Right, q.Bottom, 0, 0, 1, 1, uint32(st.FG), 255)
		return nil
	}
	if n.Kind == "icon" {
		size := int(min(b.W, b.H))
		if size > 0 {
			e, err := s.fonts.Icon(n.Label, size)
			if err != nil {
				return err
			}
			if err = emit(e, b.X+(b.W-float64(size))/2, b.Y+(b.H-float64(size))/2); err != nil {
				return err
			}
		}
	} else if label := n.DisplayLabel(); n.Kind != "box" && label != "" {
		run, e := s.fonts.Shape(st, label)
		if e != nil {
			return e
		}
		x, baseline := LabelOrigin(n, run.Width, run.BaselineOffset)
		pixel := TextPixelClip(clip)
		clip = scene.Rect{X: float64(pixel.Min.X), Y: float64(pixel.Min.Y), W: float64(pixel.Dx()), H: float64(pixel.Dy())}
		if run.Masks == nil {
			return fmt.Errorf("missing scene glyph emitter")
		}
		if e = run.Masks(x, baseline, emit); e != nil {
			return e
		}
	}
	for _, c := range n.Children {
		if e := s.contents(c); e != nil {
			return e
		}
	}
	s.texts[n] = Span{first, len(s.texture), firstI, len(s.ti)}
	return nil
}

// Render presents the prepared scene through the production retained encoder.
// Native callers may submit the returned damage only after success.
func (s *CPUScene) Render(poses []LayerPose) (ownraster.CanvasStats, error) {
	if !s.ready {
		return ownraster.CanvasStats{}, fmt.Errorf("CPU scene not prepared")
	}
	clear(s.motionPoses)
	s.motionPoses = append(s.motionPoses[:0], poses...)
	s.motionSolids = s.motionSolids[:0]
	s.motionTexts = s.motionTexts[:0]
	for i := range s.motionPoses {
		p := &s.motionPoses[i]
		r, ok := s.solids[p.Node]
		if !ok {
			return ownraster.CanvasStats{}, fmt.Errorf("unknown motion node")
		}
		if math.IsNaN(p.Scale) || math.IsInf(p.Scale, 0) {
			return ownraster.CanvasStats{}, fmt.Errorf("invalid motion scale")
		}
		if p.Logical {
			p.X *= s.scale
			p.Y *= s.scale
			p.Logical = false
		}
		s.motionSolids = append(s.motionSolids, r)
		s.motionTexts = append(s.motionTexts, s.texts[p.Node])
	}
	var shapeError error
	_, e := s.frame.DrawMotion(s.motionPoses, s.motionSolids, s.motionTexts, s.solid, s.si, s.texture, s.ti, func(p LayerPose) ([]Vertex, []Index, bool) {
		if !RerasterNeeded(s.encoder.Clipped, p) {
			return nil, nil, false
		}
		liveV, liveI, group := s.solid, s.si, s.encoder.Group
		s.solid, s.si = s.motionV[:0], s.motionI[:0]
		s.encoder.Group = 0
		if e := s.shapes(p.Node, &p, false); e != nil {
			shapeError = e
		}
		s.motionV, s.motionI = s.solid, s.si
		s.solid, s.si, s.encoder.Group = liveV, liveI, group
		return s.motionV, s.motionI, true
	})
	if e != nil {
		return ownraster.CanvasStats{}, e
	}
	if shapeError != nil {
		return ownraster.CanvasStats{}, shapeError
	}
	return s.frame.Canvas().Render(), nil
}

// IMECaret computes the candidate anchor from the active font provider using
// the same physical style and visual composing projection as the scene.
func (s *CPUScene) IMECaret(n *scene.Node) scene.Rect {
	if !s.ready || n == nil {
		return scene.Rect{}
	}
	st := ScaleStyle(n.Style, s.scale)
	d := n.TextPresentation()
	run, e := s.fonts.Shape(st, d.Text)
	if e != nil || run.CaretX == nil {
		return scene.Rect{}
	}
	return CandidateRect(n.Bounds, st, s.scale, run.CaretX(d.CandidateCaret))
}
