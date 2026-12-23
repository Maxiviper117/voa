package behavior

import (
	"fmt"
	"math"
	"strings"
)

// PopupPhase distinguishes an open popup from one retained for its exit motion.
type PopupPhase uint8

// Popup phases distinguish transition periods from settled visibility.
const (
	PopupClosed PopupPhase = iota
	PopupOpening
	PopupOpen
	PopupClosing
)

// PopupPreset selects a default set of focus and dismissal rules.
type PopupPreset uint8

// Popup presets group focus and dismissal defaults by interaction pattern.
const (
	PopoverPreset PopupPreset = iota
	DialogPreset
	TooltipPreset
	HoverCardPreset
	SheetPreset
)

// PopupConfig controls modality, focus management and dismissal.
type PopupConfig struct {
	Modal, DismissOutside, DismissEscape, RestoreFocus, TrapFocus bool
	Anchored                                                      bool
	Role                                                          string
}

// ConfigForPopup returns the interaction defaults for a popup preset.
func ConfigForPopup(p PopupPreset) PopupConfig {
	switch p {
	case DialogPreset, SheetPreset:
		return PopupConfig{Modal: true, DismissEscape: true, DismissOutside: true, RestoreFocus: true, TrapFocus: true, Role: "dialog"}
	case TooltipPreset:
		return PopupConfig{Anchored: true, Role: "tooltip", DismissEscape: true}
	case HoverCardPreset:
		return PopupConfig{Anchored: true, Role: "group", DismissOutside: true, DismissEscape: true}
	default:
		return PopupConfig{Anchored: true, Role: "dialog", DismissOutside: true, DismissEscape: true, RestoreFocus: true}
	}
}

// PopupCloseReason identifies what caused a popup to start closing.
type PopupCloseReason string

// Close reasons distinguish user dismissal from actions and programmatic closure.
const (
	CloseEscape       PopupCloseReason = "escape"
	CloseOutside      PopupCloseReason = "outside-press"
	CloseTrigger      PopupCloseReason = "trigger"
	CloseAction       PopupCloseReason = "action"
	CloseProgrammatic PopupCloseReason = "programmatic"
)

// IsDismissal reports whether the close reason represents a dismissal.
func IsDismissal(r PopupCloseReason) bool { return r == CloseEscape || r == CloseOutside }

// Popup is a state machine; Generation guards asynchronous animation completions.
type Popup[T any] struct {
	Config               PopupConfig
	Phase                PopupPhase
	Generation           uint64
	Payload              T
	TriggerID, RestoreID string
	Reason               PopupCloseReason
}

// NewPopup initializes a closed popup with the given interaction rules.
func NewPopup[T any](config PopupConfig) *Popup[T] { return &Popup[T]{Config: config} }
func (p *Popup[T]) IsOpen() bool                   { return p.Phase == PopupOpening || p.Phase == PopupOpen }
func (p *Popup[T]) Mounted() bool                  { return p.Phase != PopupClosed }
func (p *Popup[T]) Open(payload T, triggerID, focusedID string) uint64 {
	if p.IsOpen() {
		return p.Generation
	}
	p.Generation++
	p.Phase = PopupOpening
	p.Payload = payload
	p.TriggerID = triggerID
	p.RestoreID = focusedID
	if p.RestoreID == "" {
		p.RestoreID = triggerID
	}
	p.Reason = ""
	return p.Generation
}
func (p *Popup[T]) FinishOpen(g uint64) bool {
	if p.Generation != g || p.Phase != PopupOpening {
		return false
	}
	p.Phase = PopupOpen
	return true
}
func (p *Popup[T]) Close(r PopupCloseReason) (uint64, bool) {
	if !p.IsOpen() || (r == CloseEscape && !p.Config.DismissEscape) || (r == CloseOutside && !p.Config.DismissOutside) {
		return p.Generation, false
	}
	p.Generation++
	p.Phase = PopupClosing
	p.Reason = r
	return p.Generation, true
}
func (p *Popup[T]) FinishClose(g uint64) (restore string, ok bool) {
	if g != p.Generation || p.Phase != PopupClosing {
		return "", false
	}
	p.Phase = PopupClosed
	if p.Config.RestoreFocus {
		restore = p.RestoreID
	}
	var zero T
	p.Payload = zero
	p.RestoreID = ""
	p.TriggerID = ""
	return restore, true
}
func (p *Popup[T]) Toggle(payload T, id, focused string) (uint64, bool) {
	if p.IsOpen() {
		return p.Close(CloseTrigger)
	}
	return p.Open(payload, id, focused), true
}

// PopupPart describes the semantic state and relationships of one popup element.
type PopupPart struct {
	ID, Role, LabelledBy, DescribedBy, Controls string
	Expanded, Hidden, Modal, Inert              bool
}

// PopupParts groups the trigger, content and supporting semantic elements.
type PopupParts struct{ Trigger, Content, Close, Title, Description, Arrow, Backdrop, Viewport PopupPart }

func (p *Popup[T]) Parts(id string) PopupParts {
	content := id + "-content"
	title := id + "-title"
	desc := id + "-description"
	return PopupParts{
		Trigger:     PopupPart{ID: id + "-trigger", Role: "button", Controls: content, Expanded: p.IsOpen()},
		Content:     PopupPart{ID: content, Role: p.Config.Role, LabelledBy: title, DescribedBy: desc, Hidden: !p.Mounted(), Inert: !p.IsOpen(), Modal: p.Config.Modal},
		Close:       PopupPart{ID: id + "-close", Role: "button", Hidden: !p.IsOpen()},
		Title:       PopupPart{ID: title, Role: "heading", Hidden: !p.Mounted()},
		Description: PopupPart{ID: desc, Hidden: !p.Mounted()},
		Arrow:       PopupPart{ID: id + "-arrow", Hidden: !p.Config.Anchored || !p.Mounted()},
		Backdrop:    PopupPart{ID: id + "-backdrop", Hidden: !p.Config.Modal || !p.Mounted()},
		Viewport:    PopupPart{ID: id + "-viewport", Hidden: !p.Mounted()},
	}
}

// PopupSide specifies the edge of the anchor used for placement.
type PopupSide string

// Popup sides describe placement relative to the anchor.
const (
	SideTop    PopupSide = "top"
	SideBottom PopupSide = "bottom"
	SideLeft   PopupSide = "left"
	SideRight  PopupSide = "right"
)

// PopupAlign selects alignment along the anchor's chosen edge.
type PopupAlign string

// Alignment positions the popup along the selected anchor edge.
const (
	AlignStart  PopupAlign = "start"
	AlignCenter PopupAlign = "center"
	AlignEnd    PopupAlign = "end"
)

// PositionOptions configures preferred placement and collision handling.
type PositionOptions struct {
	Side                       PopupSide
	Align                      PopupAlign
	Gap, Padding, ArrowPadding float64
	RTL, DisableFlip           bool
}

// PopupPlacement describes the resolved bounds and alignment after collision handling.
type PopupPlacement struct {
	Rect             Rect
	Side             PopupSide
	Arrow            Point // local coordinates on the edge facing the anchor
	Flipped, Clipped bool
}

func oppositeSide(s PopupSide) PopupSide {
	switch s {
	case SideBottom:
		return SideTop
	case SideTop:
		return SideBottom
	case SideLeft:
		return SideRight
	default:
		return SideLeft
	}
}

// PositionPopup flips to the roomier opposite side, then bounds its placement.
// Oversize content is resized to viewport and the return reports clipping so the
// caller can enable scrolling. Anchor/viewport coordinates are native logical pixels.
func PositionPopup(anchor Rect, size Point, viewport Rect, o PositionOptions) PopupPlacement {
	if o.Side != SideTop && o.Side != SideLeft && o.Side != SideRight {
		o.Side = SideBottom
	}
	if o.Align != AlignStart && o.Align != AlignEnd {
		o.Align = AlignCenter
	}
	pad := math.Max(0, o.Padding)
	inner := Rect{viewport.X + pad, viewport.Y + pad, math.Max(0, viewport.W-2*pad), math.Max(0, viewport.H-2*pad)}
	w, h := math.Max(0, size.X), math.Max(0, size.Y)
	clipped := w > inner.W || h > inner.H
	w = math.Min(w, inner.W)
	h = math.Min(h, inner.H)
	gap := math.Max(0, o.Gap)
	room := func(s PopupSide) float64 {
		switch s {
		case SideBottom:
			return inner.Y + inner.H - (anchor.Y + anchor.H) - gap
		case SideTop:
			return anchor.Y - inner.Y - gap
		case SideLeft:
			return anchor.X - inner.X - gap
		default:
			return inner.X + inner.W - (anchor.X + anchor.W) - gap
		}
	}
	side := o.Side
	need := h
	if side == SideLeft || side == SideRight {
		need = w
	}
	if !o.DisableFlip && need > room(side) && room(oppositeSide(side)) > room(side) {
		side = oppositeSide(side)
	}
	pos := Rect{W: w, H: h}
	align := func(start, length, extent float64, invert bool) float64 {
		a := o.Align
		if invert {
			if a == AlignStart {
				a = AlignEnd
			} else if a == AlignEnd {
				a = AlignStart
			}
		}
		switch a {
		case AlignStart:
			return start
		case AlignEnd:
			return start + length - extent
		default:
			return start + (length-extent)/2
		}
	}
	switch side {
	case SideTop:
		pos.X = align(anchor.X, anchor.W, w, o.RTL)
		pos.Y = anchor.Y - gap - h
	case SideBottom:
		pos.X = align(anchor.X, anchor.W, w, o.RTL)
		pos.Y = anchor.Y + anchor.H + gap
	case SideLeft:
		pos.Y = align(anchor.Y, anchor.H, h, false)
		pos.X = anchor.X - gap - w
	case SideRight:
		pos.Y = align(anchor.Y, anchor.H, h, false)
		pos.X = anchor.X + anchor.W + gap
	}
	x, y := Clamp(pos.X, inner.X, inner.X+inner.W-w), Clamp(pos.Y, inner.Y, inner.Y+inner.H-h)
	// If no side fits, constraining position can overlap anchor; callers may choose a sheet.
	clipped = clipped || need > room(side)
	pos.X = x
	pos.Y = y
	apX, apY := math.Min(math.Max(0, o.ArrowPadding), w/2), math.Min(math.Max(0, o.ArrowPadding), h/2)
	var arrow Point
	if side == SideTop || side == SideBottom {
		arrow.X = Clamp(anchor.Center().X-x, apX, w-apX)
		if side == SideTop {
			arrow.Y = h
		}
	}
	if side == SideLeft || side == SideRight {
		arrow.Y = Clamp(anchor.Center().Y-y, apY, h-apY)
		if side == SideLeft {
			arrow.X = w
		}
	}
	return PopupPlacement{Rect: pos, Side: side, Arrow: arrow, Flipped: side != o.Side, Clipped: clipped}
}

// Layer associates a popup identity with its dismissal rules.
type Layer struct {
	ID        string
	Config    PopupConfig
	Targets   []string
	OnDismiss func(PopupCloseReason)
}

// LayerStack orders open layers for dismissal and tracks persistent targets.
type LayerStack struct {
	layers     []Layer
	persistent map[string]int
}

// Push adds a layer above the current top after validating its identity.
func (s *LayerStack) Push(v Layer) error {
	if strings.TrimSpace(v.ID) == "" {
		return fmt.Errorf("empty layer id")
	}
	for _, l := range s.layers {
		if l.ID == v.ID {
			return fmt.Errorf("layer %q already exists", v.ID)
		}
	}
	v.Targets = append([]string(nil), v.Targets...)
	s.layers = append(s.layers, v)
	return nil
}

// Remove deletes the layer with the given ID if present.
func (s *LayerStack) Remove(id string) bool {
	for i, l := range s.layers {
		if l.ID == id {
			s.layers = append(s.layers[:i], s.layers[i+1:]...)
			return true
		}
	}
	return false
}

// Top returns the uppermost layer without removing it.
func (s *LayerStack) Top() (Layer, bool) {
	if len(s.layers) == 0 {
		return Layer{}, false
	}
	l := s.layers[len(s.layers)-1]
	l.Targets = append([]string(nil), l.Targets...)
	return l, true
}

// Persist exempts a target from outside dismissal until the returned function runs.
func (s *LayerStack) Persist(target string) func() {
	if target == "" {
		return func() {}
	}
	if s.persistent == nil {
		s.persistent = map[string]int{}
	}
	s.persistent[target]++
	done := false
	return func() {
		if done {
			return
		}
		done = true
		s.persistent[target]--
		if s.persistent[target] <= 0 {
			delete(s.persistent, target)
		}
	}
}
func layerHas(l Layer, target string) bool {
	if target == l.ID {
		return true
	}
	for _, id := range l.Targets {
		if id == target {
			return true
		}
	}
	return false
}

// AllowsTarget gates input against the topmost modal layer. Floating layers above it
// and explicitly persistent regions remain usable. Unknown targets count as outside.
func (s *LayerStack) AllowsTarget(target string) bool {
	if s.persistent[target] > 0 {
		return true
	}
	for i := len(s.layers) - 1; i >= 0; i-- {
		l := s.layers[i]
		if layerHas(l, target) {
			return true
		}
		if l.Config.Modal {
			return false
		}
	}
	return true
}

// Escape routes dismissal only to the top layer, leaving lower layers untouched.
func (s *LayerStack) Escape() (string, bool) {
	l, ok := s.Top()
	if !ok || !l.Config.DismissEscape {
		return "", false
	}
	if l.OnDismiss != nil {
		l.OnDismiss(CloseEscape)
	}
	return l.ID, true
}

// OutsidePress returns consumed when a modal or dismissed top layer blocks propagation.
func (s *LayerStack) OutsidePress(target string) (dismissed string, consumed bool) {
	l, ok := s.Top()
	if !ok {
		return "", false
	}
	if s.persistent[target] > 0 || layerHas(l, target) {
		return "", false
	}
	if l.Config.DismissOutside {
		if l.OnDismiss != nil {
			l.OnDismiss(CloseOutside)
		}
		return l.ID, true
	}
	return "", !s.AllowsTarget(target)
}
