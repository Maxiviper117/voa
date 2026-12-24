package main

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/platform"
	engine "github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
	"reflect"
	"slices"
)

const stressWidth = 1160
const stressHeight = 820

type stressStyles struct {
	editor                               compiledEditor
	root, rowEven, rowOdd, label, status style.Style
}

func newStressStyles() stressStyles {
	t := taskTheme()
	blue, _ := style.NamedColor("slate-900")
	gray, _ := style.NamedColor("slate-800")
	muted, _ := style.NamedColor("slate-400")
	root := style.Style{Size: 16, FG: t.colors[tokenText], Stroke: t.colors[tokenBorder], BG: t.colors[tokenSurface]}
	row := style.Style{Row: true, Center: true, Size: 16, FG: t.colors[tokenText], Stroke: t.colors[tokenBorder], PX: 12, Gap: 12, BG: blue}
	rowAlt := row
	rowAlt.BG = gray
	label := style.Style{Size: 14, W: 116, FG: muted, Stroke: t.colors[tokenBorder]}
	status := label
	status.W = 96
	return stressStyles{taskEditorProgram(), root, row, rowAlt, label, status}
}

var stressCompiled = newStressStyles()

func legacyStressStyle(class string) style.Style {
	v, e := style.ParseClasses(class)
	if e != nil {
		panic(e)
	}
	return v
}
func stressScene(view []visibleStressRow, offset uint64, focus int, hover bool, rev uint64, typed bool) scene.Scene {
	styleOf := func(class string, resolved style.Style) style.Style {
		if typed {
			return resolved
		}
		return legacyStressStyle(class)
	}
	rootClass := "bg-slate-950"
	root := scene.SnapshotNode{Key: "root", Kind: "box", Class: rootClass, Style: styleOf(rootClass, stressCompiled.root), Caret: -1, Children: make([]scene.SnapshotNode, 0, len(view))}
	for _, row := range view {
		id := row.id
		key := fmt.Sprintf("row/%d", id)
		class := "flex-row items-center px-3 gap-3 bg-slate-900"
		compiled := stressCompiled.rowEven
		if id%2 == 1 {
			class = "flex-row items-center px-3 gap-3 bg-slate-800"
			compiled = stressCompiled.rowOdd
		}
		mask := expCondition(0)
		caret := -1
		if focus == id {
			mask = expFocused
			caret = len([]rune(row.record.title))
			if hover {
				mask |= expHovered
			}
		}
		editorClass := editorClass(mask)
		status := "Open"
		if row.record.done {
			status = "Done"
		}
		b := scene.Rect{X: 0, Y: float64(int64(row.top) - int64(offset)), W: stressWidth, H: float64(row.record.height)}
		labelClass := "w-[116px] text-sm text-slate-400"
		statusClass := "w-24 text-sm text-slate-400"
		root.Children = append(root.Children, scene.SnapshotNode{
			Key: key, Kind: "box", Class: class, Style: styleOf(class, compiled), Caret: -1, Absolute: &b,
			Children: []scene.SnapshotNode{
				{Key: key + "/id", Kind: "text", Class: labelClass, Style: styleOf(labelClass, stressCompiled.label), Label: fmt.Sprintf("#%07d", id+1), Caret: -1},
				{Key: key + "/editor", Kind: "input", Class: editorClass, Style: styleOf(editorClass, stressCompiled.editor.resolve(mask)), Label: row.record.title, Caret: caret, Binding: scene.Binding{Action: "edit", Target: scene.KeyRef{ID: id + 1, Epoch: 1}}},
				{Key: key + "/status", Kind: "text", Class: statusClass, Style: styleOf(statusClass, stressCompiled.status), Label: status, Caret: -1},
			},
		})
	}
	ref := scene.KeyRef{}
	if focus >= 0 {
		ref = scene.KeyRef{ID: focus + 1, Epoch: 1}
	}
	return scene.Scene{Revision: rev, Width: stressWidth, Height: stressHeight, Root: root, Focus: ref, FocusToken: ref.Epoch}
}

type stressAction struct {
	kind   string
	amount int
}
type flatStressRuntime struct {
	rows          flatStressRows
	offset, total uint64
	focus         int
	hover         bool
	rev           uint64
}
type packedStressRuntime struct {
	rows    packedRows
	offset  uint64
	focus   int
	hover   bool
	rev     uint64
	visible []visibleStressRow
	snap    *expSnapshot
	paths   map[string][]int
}

func capScroll(n int64, total uint64) uint64 {
	maxOffset := int64(total) - stressHeight
	if maxOffset < 0 {
		maxOffset = 0
	}
	return uint64(max(0, min(n, maxOffset)))
}
func visibleFocus(v []visibleStressRow, focus int) bool {
	for _, r := range v {
		if r.id == focus {
			return true
		}
	}
	return false
}
func chooseStressFocus(v []visibleStressRow) int {
	if len(v) == 0 {
		return -1
	}
	return v[len(v)/2].id
}
func newFlatStress(n int, offset uint64) *flatStressRuntime {
	rows := buildFlat(n)
	total := rows.total()
	offset = capScroll(int64(offset), total)
	focus := chooseStressFocus(rows.window(offset, stressHeight))
	return &flatStressRuntime{rows, offset, total, focus, false, 1}
}
func newPackedStress(n int, offset uint64) *packedStressRuntime {
	rows := buildPacked(n, makeStressRecord)
	offset = capScroll(int64(offset), rows.total())
	visible := rows.window(offset, stressHeight)
	focus := chooseStressFocus(visible)
	x := &packedStressRuntime{rows: rows, offset: offset, focus: focus, rev: 1, visible: visible}
	x.rebuild()
	return x
}
func (x *flatStressRuntime) view() scene.Scene {
	return stressScene(x.rows.window(x.offset, stressHeight), x.offset, x.focus, x.hover, x.rev, false)
}
func editStress(title string, insert bool) string {
	if insert {
		return title + "x"
	}
	if len(title) == 0 {
		return title
	}
	r := []rune(title)
	return string(r[:len(r)-1])
}
func (x *flatStressRuntime) apply(action stressAction) {
	switch action.kind {
	case "edit":
		if x.focus >= 0 {
			r := x.rows.get(x.focus)
			r.title = editStress(r.title, action.amount > 0)
			x.rows = x.rows.set(x.focus, r)
		}
	case "hover":
		x.hover = action.amount > 0
	case "scroll":
		x.offset = capScroll(int64(x.offset)+int64(action.amount), x.total)
		if !visibleFocus(x.rows.window(x.offset, stressHeight), x.focus) {
			x.focus = -1
			x.hover = false
		}
	case "jump":
		x.offset = capScroll(int64(action.amount), x.total)
		x.focus = chooseStressFocus(x.rows.window(x.offset, stressHeight))
		x.hover = false
	default:
		panic("unknown action")
	}
	x.rev++
}
func (x *packedStressRuntime) rebuild() {
	s := stressScene(x.visible, x.offset, x.focus, x.hover, x.rev, true)
	x.snap, x.paths = freezeExp(s)
}
func (x *packedStressRuntime) apply(action stressAction) (old, next *expSnapshot, scrollDelta int, structural bool) {
	old = x.snap
	x.rev++
	switch action.kind {
	case "edit", "hover":
		if x.focus < 0 {
			return old, old, 0, false
		}
		r := x.rows.get(x.focus)
		if action.kind == "edit" {
			r.title = editStress(r.title, action.amount > 0)
			x.rows = x.rows.set(x.focus, r)
		} else {
			x.hover = action.amount > 0
		}
		for i := range x.visible {
			if x.visible[i].id == x.focus {
				x.visible = slices.Clone(x.visible)
				x.visible[i].record = r
				break
			}
		}
		mask := expFocused
		if x.hover {
			mask |= expHovered
		}
		path := x.paths[fmt.Sprintf("row/%d/editor", x.focus)]
		next = old.edit(path, func(n *scene.SnapshotNode) {
			n.Label = r.title
			n.Caret = len([]rune(r.title))
			n.Style = stressCompiled.editor.resolve(mask)
			// Class is retained only for oracle diagnostics; typed consumers
			// need no runtime strings.
			n.Class = editorClass(mask)
		})
		next.rev = x.rev
		x.snap = next
	case "scroll", "jump":
		previous, focus := x.offset, x.focus
		if action.kind == "scroll" {
			x.offset = capScroll(int64(x.offset)+int64(action.amount), x.rows.total())
		} else {
			x.offset = capScroll(int64(action.amount), x.rows.total())
		}
		x.visible = x.rows.window(x.offset, stressHeight)
		if action.kind == "jump" {
			x.focus = chooseStressFocus(x.visible)
			x.hover = false
		} else if !visibleFocus(x.visible, x.focus) {
			x.focus = -1
			x.hover = false
		}
		// Only pure integer scrolls preserving focus/paint allow screen-space
		// reuse. Jump or focus change must invalidate the retained image.
		if action.kind == "scroll" && focus == x.focus {
			scrollDelta = int(int64(x.offset) - int64(previous))
		}
		structural = true
		x.rebuild()
		next = x.snap
	default:
		panic("unknown action")
	}
	return
}
func equalStressScenes(a, b scene.Scene) bool { return reflect.DeepEqual(a, b) }

func applyStressNative(r *engine.Renderer, x *packedStressRuntime, action stressAction, damage bool) (diffMetrics, platform.AtlasStats, error) {
	old, next, delta, structural := x.apply(action)
	if structural {
		if damage && delta != 0 {
			r.Atlas.ExperimentalScrollBy(delta)
		}
		return diffMetrics{}, platform.AtlasStats{}, r.Apply(next.thaw())
	}
	var st platform.AtlasStats
	var err error
	d := diffSnapshots(old, next, func(d expDelta) {
		if err != nil {
			return
		}
		if d.phases&expLayout != 0 {
			err = fmt.Errorf("layout dirty")
			return
		}
		n := r.Tree.Nodes[d.after.Key]
		st, err = r.Atlas.ExperimentalPatchFixedEditor(n, d.after.Label, d.after.Caret, d.after.Style)
	})
	r.Current.Revision = next.rev
	return d, st, err
}
