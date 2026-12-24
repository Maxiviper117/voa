package main

import (
	"fmt"
	"math/rand"
	"os"
	"reflect"
	"strconv"
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
)

// ownProjection shares the very same packed persistent indexed model and
// actions, but publishes visible row changes directly instead of freezing and
// thawing the entire visible scene. Immutable row snapshots are reused.
type ownProjection struct {
	rows    packedRows
	offset  uint64
	focus   int
	hover   bool
	rev     uint64
	visible []visibleStressRow
	cached  map[int]ownProjectionRow
}
type ownProjectionRow struct {
	record         stressRecord
	focused, hover bool
	node           scene.SnapshotNode
}

func newOwnProjection(n int, offset uint64) *ownProjection {
	rows := buildPacked(n, makeStressRecord)
	offset = capScroll(int64(offset), rows.total())
	visible := rows.window(offset, stressHeight)
	return &ownProjection{rows: rows, offset: offset, focus: chooseStressFocus(visible), rev: 1, visible: visible, cached: map[int]ownProjectionRow{}}
}
func (x *ownProjection) step(a stressAction) {
	x.rev++
	switch a.kind {
	case "edit":
		if x.focus < 0 {
			return
		}
		r := x.rows.get(x.focus)
		r.title = editStress(r.title, a.amount > 0)
		x.rows = x.rows.set(x.focus, r)
		for i := range x.visible {
			if x.visible[i].id == x.focus {
				x.visible[i].record = r
				break
			}
		}
	case "hover":
		if x.focus >= 0 {
			x.hover = a.amount > 0
		}
	case "scroll":
		x.offset = capScroll(int64(x.offset)+int64(a.amount), x.rows.total())
		x.visible = x.rows.window(x.offset, stressHeight)
		if !visibleFocus(x.visible, x.focus) {
			x.focus = -1
			x.hover = false
		}
	case "jump":
		x.offset = capScroll(int64(a.amount), x.rows.total())
		x.visible = x.rows.window(x.offset, stressHeight)
		x.focus = chooseStressFocus(x.visible)
		x.hover = false
	default:
		panic("unknown action")
	}
}
func (x *ownProjection) scene() scene.Scene {
	root := scene.SnapshotNode{Key: "root", Kind: "box", Class: "bg-slate-950", Style: stressCompiled.root, Caret: -1, Children: make([]scene.SnapshotNode, 0, len(x.visible))}
	next := make(map[int]ownProjectionRow, len(x.visible))
	for _, row := range x.visible {
		focused := x.focus == row.id
		hover := focused && x.hover
		c, ok := x.cached[row.id]
		if !ok || c.record != row.record || c.focused != focused || c.hover != hover {
			// Reuse the existing Voa view builder for changed rows; no parallel UI
			// implementation or hardcoded geometry is introduced here.
			s := stressScene([]visibleStressRow{row}, x.offset, x.focus, x.hover, x.rev, true)
			c = ownProjectionRow{row.record, focused, hover, s.Root.Children[0]}
		}
		node := c.node
		r := *node.Absolute
		r.Y = float64(int64(row.top) - int64(x.offset))
		node.Absolute = &r
		root.Children = append(root.Children, node)
		next[row.id] = c
	}
	x.cached = next
	ref := scene.KeyRef{}
	if x.focus >= 0 {
		ref = scene.KeyRef{ID: x.focus + 1, Epoch: 1}
	}
	return scene.Scene{Revision: x.rev, Width: stressWidth, Height: stressHeight, Root: root, Focus: ref, FocusToken: ref.Epoch}
}
func TestOwnProjectionExact(t *testing.T) {
	if os.Getenv("VOA_OWN_ORACLE") == "" {
		t.Skip("VOA_OWN_ORACLE=1")
	}
	n, _ := strconv.Atoi(os.Getenv("VOA_STRESS_ROWS"))
	if n == 0 {
		n = 1000000
	}
	oracle := newPackedStress(n, 12345600)
	candidate := newOwnProjection(n, 12345600)
	if !reflect.DeepEqual(oracle.snap.thaw(), candidate.scene()) {
		t.Fatal("initial mismatch")
	}
	rng := rand.New(rand.NewSource(8741))
	for i := range 1000 {
		a := stressAction{}
		switch i % 5 {
		case 0:
			a = stressAction{"jump", rng.Intn(n*64 - 820)}
		case 1:
			a = stressAction{"edit", 1}
		case 2:
			a = stressAction{"scroll", rng.Intn(101) - 50}
		case 3:
			a = stressAction{"hover", rng.Intn(2)}
		case 4:
			a = stressAction{"edit", -1}
		}
		oracle.apply(a)
		candidate.step(a)
		want, got := oracle.snap.thaw(), candidate.scene()
		// Existing experimental graph skips publishing an identical scene; logical
		// revision still advances. Compare rendered inputs with revision normalized.
		want.Revision = got.Revision
		if !reflect.DeepEqual(want, got) {
			t.Fatal(fmt.Sprintf("scene mismatch %d %+v", i, a))
		}
	}
	t.Log("1,000 exact projected row scenes matched prior persistent runtime")
}
