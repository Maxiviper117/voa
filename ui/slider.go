package ui

import (
	"fmt"
	"github.com/Maxiviper117/voa/behavior"
	"math"
)

const sliderKeyboardStep = 5

// Slider binds an integer signal to a labeled slider with pointer and keyboard input.
func Slider(s *Scope, label string, value *Signal[int], opts ControlOptions) *Control {
	fill, empty := Box(""), Box("")
	rail := Box("", fill, empty)
	bar := Box("justify-center", rail)
	thumb := Box("")
	before, after := Box(""), Box("flex-1")
	overlay := Box("flex-row items-center", before, thumb, after)
	track := Box("", bar, overlay)
	desc := Text("", "")
	root := Box("", track, desc)
	c := &Control{Root: root, semantics: Semantics{Role: "slider", Name: label}, drag: behavior.NewDrag(behavior.DragThreshold)}
	original := value.Peek()
	c.dragStart = func() { original = value.Peek() }
	c.dragCancel = func() { value.Set(original) }
	set := func(v int) { value.Set(max(0, min(100, v))) }
	c.rangeSet = set
	c.rangeValue = func() int { return max(0, min(100, value.Peek())) }
	c.activate = func(x, y float64) {
		b := track.Bounds
		tw := thumb.Bounds.W
		span := max(1, b.W-tw)
		set(int(math.Round(100 * (x - b.X - tw/2) / span)))
	}
	c.key = func(e ControlInput) bool {
		switch e.Key {
		case 1073741904, 1073741905:
			set(value.Peek() - sliderKeyboardStep)
		case 1073741903, 1073741906:
			set(value.Peek() + sliderKeyboardStep)
		case 1073741898:
			set(0)
		case 1073741901:
			set(100)
		default:
			return false
		}
		return true
	}
	c = attach(s, c, opts, map[string]slot{
		"root":      {root, "flex-row items-center h-8 gap-3", ""},
		"control":   {track, "stack w-52 h-6", ""},
		"track":     {rail, "h-1.5 flex-row items-center", "rounded-full bg-zinc-200"},
		"indicator": {fill, "h-1.5", "rounded-full bg-zinc-950 disabled:bg-zinc-400"},
		"remainder": {empty, "flex-1 h-1.5", ""},
		"thumb":     {thumb, "size-4", "bg-white rounded-full border-2 border-zinc-950 hover:border-zinc-600 focus-visible:ring-2 focus-visible:ring-blue-500 disabled:border-zinc-400"},
		"label":     {desc, "w-12 text-sm", "text-zinc-600"},
	}, func(r Read) {
		v := max(0, min(100, value.Get(r)))
		desc.Label = fmt.Sprintf("%d%%", v)
		c.semantics.Value = desc.Label
	})
	base := c.update
	c.update = func() {
		base()
		v := float64(max(0, min(100, value.Peek()))) / 100
		span := max(0, track.Style.W-thumb.Style.W)
		pos := span * v
		before.Style.W = pos
		if pos <= 0 {
			overlay.Children = []*Node{thumb, after}
		} else {
			overlay.Children = []*Node{before, thumb, after}
		}
		fill.Style.W = pos + thumb.Style.W/2
		rail.Children = []*Node{fill, empty}
	}
	c.refresh()
	return c
}

// FocusScope retains control identity by pointer even when layout or order changes.
// Modal layers restrict pointer and keyboard routing to the active layer.
