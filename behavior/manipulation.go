package behavior

import (
	"fmt"
	"math"
	"slices"
	"time"
)

// Preview is a transactional draft. Commit returns changed=false for no-op.
type Preview[T comparable] struct {
	original, draft T
	active          bool
}

func NewPreview[T comparable](value T) *Preview[T] { return &Preview[T]{original: value, draft: value} }
func (p *Preview[T]) Begin() bool {
	if p.active {
		return false
	}
	p.draft = p.original
	p.active = true
	return true
}
func (p *Preview[T]) Try(v T) bool {
	if !p.active || v == p.draft {
		return false
	}
	p.draft = v
	return true
}
func (p *Preview[T]) Value() T {
	if p.active {
		return p.draft
	}
	return p.original
}
func (p *Preview[T]) Commit() (T, bool) {
	changed := p.active && p.draft != p.original
	if p.active {
		p.original = p.draft
	}
	p.active = false
	return p.original, changed
}
func (p *Preview[T]) Cancel() T    { p.active = false; p.draft = p.original; return p.original }
func (p *Preview[T]) Reset(v T)    { p.active = false; p.original = v; p.draft = v }
func (p *Preview[T]) Active() bool { return p.active }
func manipSnap(v, step float64) float64 {
	if step > 0 && !math.IsNaN(step) && !math.IsInf(step, 0) {
		return math.Round(v/step) * step
	}
	return v
}

type MoveOptions struct {
	Bounds       *Rect
	Step         Point
	LockX, LockY bool
}
type Move struct {
	Preview *Preview[Rect]
	opts    MoveOptions
	origin  Rect
}

func NewMove(rect Rect, opts MoveOptions) *Move { return &Move{Preview: NewPreview(rect), opts: opts} }
func (m *Move) Begin() bool {
	if !m.Preview.Begin() {
		return false
	}
	m.origin = m.Preview.Value()
	return true
}
func (m *Move) MoveBy(delta Point) bool {
	if !m.Preview.Active() || !dragPointFinite(delta) {
		return false
	}
	r := m.origin
	if !m.opts.LockX {
		r.X = manipSnap(r.X+delta.X, m.opts.Step.X)
	}
	if !m.opts.LockY {
		r.Y = manipSnap(r.Y+delta.Y, m.opts.Step.Y)
	}
	if b := m.opts.Bounds; b != nil {
		r.X = Clamp(r.X, b.X, b.X+b.W-r.W)
		r.Y = Clamp(r.Y, b.Y, b.Y+b.H-r.H)
	}
	return m.Preview.Try(r)
}
func (m *Move) Nudge(delta Point) bool {
	if !m.Preview.Active() {
		return false
	}
	r := m.Preview.Value()
	return m.MoveBy(Point{r.X - m.origin.X + delta.X, r.Y - m.origin.Y + delta.Y})
}
func MoveMessage(label string, p Point) string { return fmt.Sprintf("%s at %g, %g", label, p.X, p.Y) }

type ResizeEdge uint8

const (
	ResizeLeft ResizeEdge = 1 << iota
	ResizeRight
	ResizeTop
	ResizeBottom
)

type ResizeOptions struct {
	Bounds         *Rect
	Min, Max, Step Point
}
type Resize struct {
	Preview *Preview[Rect]
	opts    ResizeOptions
	origin  Rect
	edge    ResizeEdge
}

func NewResize(rect Rect, opts ResizeOptions) *Resize {
	return &Resize{Preview: NewPreview(rect), opts: opts}
}
func (r *Resize) Begin(edge ResizeEdge) bool {
	if edge == 0 || edge&^(ResizeLeft|ResizeRight|ResizeTop|ResizeBottom) != 0 || edge&ResizeLeft != 0 && edge&ResizeRight != 0 || edge&ResizeTop != 0 && edge&ResizeBottom != 0 {
		return false
	}
	if !r.Preview.Begin() {
		return false
	}
	r.edge = edge
	r.origin = r.Preview.Value()
	return true
}
func (r *Resize) By(delta Point) bool {
	if !r.Preview.Active() || !dragPointFinite(delta) {
		return false
	}
	orig := r.origin
	axis := func(start, length, delta, minLen, maxLen, step float64, negative, positive bool, boundStart, boundLen float64) (float64, float64) {
		if !negative && !positive {
			return start, length
		}
		m := max(0, minLen)
		if maxLen <= 0 {
			maxLen = math.MaxFloat64
		}
		maxLen = max(m, maxLen)
		available := math.MaxFloat64
		if r.opts.Bounds != nil {
			if negative {
				available = start + length - boundStart
			} else {
				available = boundStart + boundLen - start
			}
			available = max(0, available)
		}
		maxLen = min(available, maxLen)
		m = min(m, maxLen)
		n := length + delta
		if negative {
			n = length - delta
		}
		n = Clamp(manipSnap(n, step), m, maxLen)
		if negative {
			return start + length - n, n
		}
		return start, n
	}
	b := Rect{}
	if r.opts.Bounds != nil {
		b = *r.opts.Bounds
	}
	nx, nw := axis(orig.X, orig.W, delta.X, r.opts.Min.X, r.opts.Max.X, r.opts.Step.X, r.edge&ResizeLeft != 0, r.edge&ResizeRight != 0, b.X, b.W)
	ny, nh := axis(orig.Y, orig.H, delta.Y, r.opts.Min.Y, r.opts.Max.Y, r.opts.Step.Y, r.edge&ResizeTop != 0, r.edge&ResizeBottom != 0, b.Y, b.H)
	return r.Preview.Try(Rect{nx, ny, nw, nh})
}

// Nudge resizes from the original anchored edge using a relative keyboard delta.
func (r *Resize) Nudge(delta Point) bool {
	if !r.Preview.Active() {
		return false
	}
	v := r.Preview.Value()
	o := r.origin
	dx, dy := 0.0, 0.0
	if r.edge&ResizeRight != 0 {
		dx = v.W - o.W
	}
	if r.edge&ResizeLeft != 0 {
		dx = o.W - v.W
	}
	if r.edge&ResizeBottom != 0 {
		dy = v.H - o.H
	}
	if r.edge&ResizeTop != 0 {
		dy = o.H - v.H
	}
	return r.By(Point{dx + delta.X, dy + delta.Y})
}
func ResizeMessage(label string, r Rect) string {
	return fmt.Sprintf("%s resized to %g × %g", label, r.W, r.H)
}

// Swipe actions expose a transient signed offset and explicit outcome on release.
// Leftward swipes expose trailing actions; rightward swipes expose leading ones.
type SwipeOptions struct {
	Leading, Trailing float64
	FullSwipe         float64
	AllowFull         bool
}
type SwipeResult struct {
	Offset         float64
	Open, Activate bool
	Direction      int
}
type SwipeActions struct {
	opts           SwipeOptions
	offset, origin float64
	active         bool
}

func NewSwipeActions(opts SwipeOptions) *SwipeActions { return &SwipeActions{opts: opts} }
func (s *SwipeActions) Begin() bool {
	if s.active {
		return false
	}
	s.origin = s.offset
	s.active = true
	return true
}
func (s *SwipeActions) Offset() float64 { return s.offset }
func (s *SwipeActions) By(dx float64) bool {
	if !s.active || math.IsNaN(dx) || math.IsInf(dx, 0) {
		return false
	}
	extra := 0.0
	if s.opts.AllowFull {
		extra = max(0, s.opts.FullSwipe)
	}
	lo, hi := -max(0, s.opts.Trailing), max(0, s.opts.Leading)
	if s.opts.Trailing > 0 {
		lo -= extra
	}
	if s.opts.Leading > 0 {
		hi += extra
	}
	n := Clamp(s.origin+dx, lo, hi)
	changed := s.offset != n
	s.offset = n
	return changed
}
func (s *SwipeActions) Release() SwipeResult {
	if !s.active {
		return SwipeResult{Offset: s.offset, Open: s.offset != 0}
	}
	s.active = false
	dir := 1
	width := s.opts.Leading
	if s.offset < 0 {
		dir = -1
		width = s.opts.Trailing
	}
	if s.opts.AllowFull && width > 0 && s.opts.FullSwipe > 0 && math.Abs(s.offset) >= s.opts.FullSwipe {
		s.offset = 0
		return SwipeResult{Activate: true, Direction: dir}
	}
	if width > 0 && math.Abs(s.offset) >= width/2 {
		s.offset = float64(dir) * width
		return SwipeResult{Offset: s.offset, Open: true, Direction: dir}
	}
	s.offset = 0
	return SwipeResult{}
}
func (s *SwipeActions) Cancel() float64 {
	if s.active {
		s.offset = s.origin
	}
	s.active = false
	return s.offset
}
func (s *SwipeActions) Close() { s.active = false; s.offset = 0 }

// Hold and repeat are clock-driven: Tick returns how many actions became due.
// MaxBurst caps catch-up to avoid unbounded work after a long stalled frame.
// A zero Repeat interval means run only once.
type Hold struct {
	Delay, Repeat time.Duration
	MaxBurst      int
	active, fired bool
	next          time.Time
}

func NewHold(delay, repeat time.Duration) *Hold {
	return &Hold{Delay: max(0, delay), Repeat: max(0, repeat), MaxBurst: 32}
}
func (h *Hold) Press(now time.Time) bool {
	if h.active {
		return false
	}
	h.active = true
	h.fired = false
	h.next = now.Add(h.Delay)
	return true
}
func (h *Hold) Tick(now time.Time) int {
	if !h.active || h.fired || now.Before(h.next) {
		return 0
	}
	if h.Repeat <= 0 {
		h.fired = true
		return 1
	}
	count := int64(now.Sub(h.next)/h.Repeat) + 1
	burst := max(1, h.MaxBurst)
	// move next deadline past now even if some events have been coalesced.
	h.next = now.Add(h.Repeat - now.Sub(h.next)%h.Repeat)
	return int(min(count, int64(burst)))
}
func (h *Hold) Release() { h.active = false }
func (h *Hold) Cancel()  { h.Release() }

type Repeat struct {
	hold   *Hold
	active bool
}

func NewRepeat(initial, interval time.Duration) *Repeat {
	return &Repeat{hold: NewHold(initial, interval)}
}
func (r *Repeat) Press(now time.Time) int {
	if r.active {
		return 0
	}
	r.active = true
	r.hold.Press(now)
	return 1
}
func (r *Repeat) Tick(now time.Time) int {
	if !r.active {
		return 0
	}
	return r.hold.Tick(now)
}
func (r *Repeat) Release() { r.active = false; r.hold.Release() }
func (r *Repeat) Cancel()  { r.Release() }

// Area maps pointer coordinates to a bounded, optionally stepped 2D value.
type Area struct {
	Bounds         Rect
	Min, Max, Step Point
	FlipY          bool
}

func (a Area) At(pointer Point) Point {
	x, y := 0.0, 0.0
	if a.Bounds.W > 0 {
		x = Clamp((pointer.X-a.Bounds.X)/a.Bounds.W, 0, 1)
	}
	if a.Bounds.H > 0 {
		y = Clamp((pointer.Y-a.Bounds.Y)/a.Bounds.H, 0, 1)
	}
	if a.FlipY {
		y = 1 - y
	}
	return Point{Clamp(a.Min.X+manipSnap(x*(a.Max.X-a.Min.X), a.Step.X), a.Min.X, a.Max.X), Clamp(a.Min.Y+manipSnap(y*(a.Max.Y-a.Min.Y), a.Step.Y), a.Min.Y, a.Max.Y)}
}
func (a Area) Position(value Point) Point {
	x, y := 0.0, 0.0
	if a.Max.X > a.Min.X {
		x = Clamp((value.X-a.Min.X)/(a.Max.X-a.Min.X), 0, 1)
	}
	if a.Max.Y > a.Min.Y {
		y = Clamp((value.Y-a.Min.Y)/(a.Max.Y-a.Min.Y), 0, 1)
	}
	if a.FlipY {
		y = 1 - y
	}
	return Point{a.Bounds.X + x*a.Bounds.W, a.Bounds.Y + y*a.Bounds.H}
}

// Span interval endpoints are half-open, so touching endpoints don't overlap.
type Span struct {
	ID, Track  string
	Start, End float64
}
type SpanOptions struct {
	Min, Max, Step, MinLength, MaxLength float64
	DisallowOverlap                      bool
}
type Spans struct {
	original, draft []Span
	opts            SpanOptions
	active          bool
}

func spanValid(s Span) bool {
	return s.ID != "" && s.Track != "" && s.End > s.Start && !math.IsNaN(s.Start) && !math.IsNaN(s.End) && !math.IsInf(s.Start, 0) && !math.IsInf(s.End, 0)
}
func IsSpanFree(spans []Span, candidate Span) bool {
	if !spanValid(candidate) {
		return false
	}
	for _, s := range spans {
		if s.ID != candidate.ID && s.Track == candidate.Track && s.Start < candidate.End && candidate.Start < s.End {
			return false
		}
	}
	return true
}
func NewSpans(spans []Span, opts SpanOptions) (*Spans, error) {
	if math.IsNaN(opts.Min) || math.IsNaN(opts.Max) || opts.Max <= opts.Min || opts.MinLength < 0 || opts.MinLength > opts.Max-opts.Min || (opts.MaxLength > 0 && opts.MaxLength < opts.MinLength) {
		return nil, fmt.Errorf("invalid span bounds")
	}
	keys := []string{}
	for _, s := range spans {
		keys = append(keys, s.ID)
		length := s.End - s.Start
		if !spanValid(s) || s.Start < opts.Min || s.End > opts.Max || length < opts.MinLength || opts.MaxLength > 0 && length > opts.MaxLength || opts.DisallowOverlap && !IsSpanFree(spans, s) {
			return nil, fmt.Errorf("invalid span %s", s.ID)
		}
	}
	if !dragUnique(keys) {
		return nil, fmt.Errorf("duplicate span id")
	}
	return &Spans{original: slices.Clone(spans), opts: opts}, nil
}
func (s *Spans) Rows() []Span {
	if s.active {
		return slices.Clone(s.draft)
	}
	return slices.Clone(s.original)
}
func (s *Spans) Begin() bool {
	if s.active {
		return false
	}
	s.active = true
	s.draft = slices.Clone(s.original)
	return true
}
func (s *Spans) allowed(p Span) bool {
	length := p.End - p.Start
	return spanValid(p) && p.Start >= s.opts.Min && p.End <= s.opts.Max && length >= s.opts.MinLength && (s.opts.MaxLength <= 0 || length <= s.opts.MaxLength) && (!s.opts.DisallowOverlap || IsSpanFree(s.draft, p))
}
func (s *Spans) snap(v float64) float64 { return s.opts.Min + manipSnap(v-s.opts.Min, s.opts.Step) }
func (s *Spans) Draw(id, track string, a, b float64) bool {
	if !s.active || slices.ContainsFunc(s.draft, func(p Span) bool { return p.ID == id }) {
		return false
	}
	start, end := Clamp(s.snap(min(a, b)), s.opts.Min, s.opts.Max), Clamp(s.snap(max(a, b)), s.opts.Min, s.opts.Max)
	length := max(s.opts.MinLength, end-start)
	if s.opts.MaxLength > 0 {
		length = min(length, s.opts.MaxLength)
	}
	if length <= 0 {
		length = s.opts.Step
	}
	start = Clamp(start, s.opts.Min, s.opts.Max-length)
	p := Span{id, track, start, start + length}
	if !s.allowed(p) {
		return false
	}
	s.draft = append(s.draft, p)
	return true
}
func (s *Spans) Move(id, track string, start float64) bool {
	if !s.active {
		return false
	}
	i := slices.IndexFunc(s.draft, func(p Span) bool { return p.ID == id })
	if i < 0 {
		return false
	}
	p := s.draft[i]
	length := p.End - p.Start
	start = Clamp(s.snap(start), s.opts.Min, s.opts.Max-length)
	p.Start, p.End, p.Track = start, start+length, track
	if p == s.draft[i] || !s.allowed(p) {
		return false
	}
	s.draft[i] = p
	return true
}
func (s *Spans) Resize(id string, value float64, startEdge bool) bool {
	if !s.active {
		return false
	}
	i := slices.IndexFunc(s.draft, func(p Span) bool { return p.ID == id })
	if i < 0 {
		return false
	}
	p := s.draft[i]
	v := s.snap(value)
	maxLen := s.opts.MaxLength
	if maxLen <= 0 {
		maxLen = s.opts.Max - s.opts.Min
	}
	if startEdge {
		p.Start = Clamp(v, max(s.opts.Min, p.End-maxLen), p.End-s.opts.MinLength)
	} else {
		p.End = Clamp(v, p.Start+s.opts.MinLength, min(s.opts.Max, p.Start+maxLen))
	}
	if p == s.draft[i] || !s.allowed(p) {
		return false
	}
	s.draft[i] = p
	return true
}
func (s *Spans) Delete(id string) bool {
	if !s.active {
		return false
	}
	i := slices.IndexFunc(s.draft, func(p Span) bool { return p.ID == id })
	if i < 0 {
		return false
	}
	s.draft = slices.Delete(s.draft, i, i+1)
	return true
}
func (s *Spans) Drop() ([]Span, bool) {
	if !s.active {
		return s.Rows(), false
	}
	changed := !slices.Equal(s.original, s.draft)
	s.original = slices.Clone(s.draft)
	s.Cancel()
	return s.Rows(), changed
}
func (s *Spans) Cancel() { s.active = false; s.draft = nil }

type StackedSpan struct {
	Span
	Lane int
}

func StackSpans(spans []Span) []StackedSpan {
	sorted := slices.Clone(spans)
	slices.SortStableFunc(sorted, func(a, b Span) int {
		if a.Track < b.Track {
			return -1
		}
		if a.Track > b.Track {
			return 1
		}
		if a.Start < b.Start {
			return -1
		}
		if a.Start > b.Start {
			return 1
		}
		return 0
	})
	ends := map[string][]float64{}
	out := []StackedSpan{}
	for _, s := range sorted {
		if !spanValid(s) {
			continue
		}
		lanes := ends[s.Track]
		lane := 0
		for lane < len(lanes) && lanes[lane] > s.Start {
			lane++
		}
		if lane == len(lanes) {
			lanes = append(lanes, s.End)
		} else {
			lanes[lane] = s.End
		}
		ends[s.Track] = lanes
		out = append(out, StackedSpan{s, lane})
	}
	return out
}
func SpansMessage(action string, s Span) string {
	return fmt.Sprintf("%s %s on %s, %g–%g", action, s.ID, s.Track, s.Start, s.End)
}
