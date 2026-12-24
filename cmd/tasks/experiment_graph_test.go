package main

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/scene"
	"slices"
)

type expSource uint8

const (
	sourceTitle expSource = iota + 1
	sourceCaret
	sourceHover
	sourceUnrelated
	sourceBranch
	sourceAlternative
)

type expRead struct {
	model expModel
	deps  uint64
}

func (r *expRead) track(s expSource) { r.deps |= 1 << s }

type expModel struct {
	rows         expVec[task]
	focus, caret int
	hover        bool
	unrelated    int
	branch       bool
	alternative  string
}

func (r *expRead) title() string {
	r.track(sourceTitle)
	return r.model.rows.get(r.model.focus - 1).title
}
func (r *expRead) caret() int         { r.track(sourceCaret); return r.model.caret }
func (r *expRead) hover() bool        { r.track(sourceHover); return r.model.hover }
func (r *expRead) alternate() string  { r.track(sourceAlternative); return r.model.alternative }
func (r *expRead) useAlternate() bool { r.track(sourceBranch); return r.model.branch }

type expMemo[T comparable] struct {
	value       T
	deps        uint64
	initialized bool
	evaluations int
	pick        func(*expRead) T
}

func (m expMemo[T]) stage(model expModel, dirty uint64) (expMemo[T], bool) {
	if m.initialized && m.deps&dirty == 0 {
		return m, false
	}
	r := expRead{model: model}
	value := m.pick(&r)
	change := !m.initialized || value != m.value
	m.value, m.deps, m.initialized = value, r.deps, true
	m.evaluations++
	return m, change
}

type editorValue struct {
	label string
	caret int
}
type expRuntime struct {
	model   expModel
	memo    expMemo[editorValue]
	styles  expMemo[expCondition]
	program compiledEditor
	mail    expMailbox
	path    []int
}

func newExpRuntime(m board, snapshot *expSnapshot, path []int) *expRuntime {
	model := expModel{rows: makeExpVec(m.rows), focus: m.focus, caret: m.caret}
	x := &expRuntime{model: model, program: taskEditorProgram(), path: path}
	x.memo = expMemo[editorValue]{pick: func(r *expRead) editorValue { return editorValue{r.title(), r.caret()} }}
	x.styles = expMemo[expCondition]{pick: func(r *expRead) expCondition {
		c := expFocused
		if r.hover() {
			c |= expHovered
		}
		return c
	}}
	x.memo, _ = x.memo.stage(model, ^uint64(0))
	x.styles, _ = x.styles.stage(model, ^uint64(0))
	if err := x.mail.publish(snapshot); err != nil {
		panic(err)
	}
	return x
}

// Reducer writes return the exact typed dirty sources. The experiment's scope
// is the active editor and local hover state, not the entire Tasks application.
func (x *expRuntime) edit(e message) error {
	m := x.model
	r := []rune(m.rows.get(m.focus - 1).title)
	if e.kind == insert {
		s := []rune(e.text)
		r = slices.Insert(r, m.caret, s...)
		m.caret += len(s)
	} else if e.kind == erase && m.caret > 0 {
		r = slices.Delete(r, m.caret-1, m.caret)
		m.caret--
	} else {
		return nil
	}
	row := m.rows.get(m.focus - 1)
	title := string(r)
	dirty := uint64(0)
	if row.title != title {
		row.title = title
		m.rows = m.rows.set(m.focus-1, row)
		dirty |= 1 << sourceTitle
	}
	if m.caret != x.model.caret {
		dirty |= 1 << sourceCaret
	}
	return x.commit(m, dirty)
}
func (x *expRuntime) setHover(h bool) error {
	m := x.model
	if m.hover == h {
		return nil
	}
	m.hover = h
	return x.commit(m, 1<<sourceHover)
}
func (x *expRuntime) incrementUnrelated() error {
	m := x.model
	m.unrelated++
	return x.commit(m, 1<<sourceUnrelated)
}
func (x *expRuntime) commit(candidate expModel, dirty uint64) (err error) {
	// Candidate memo values and dynamic dependency edges never escape on failure.
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("candidate rejected: %v", p)
		}
	}()
	if dirty == 0 {
		return nil
	}
	memo, labelChanged := x.memo.stage(candidate, dirty)
	styled, styleChanged := x.styles.stage(candidate, dirty)
	old := x.mail.latest.Load()
	if labelChanged || styleChanged {
		next := old.edit(x.path, func(n *scene.SnapshotNode) {
			if labelChanged {
				n.Label = memo.value.label
				n.Caret = memo.value.caret
			}
			if styleChanged {
				n.Style = x.program.resolve(styled.value)
			}
		})
		if e := x.mail.publish(next); e != nil {
			return e
		}
	}
	x.memo, x.styles, x.model = memo, styled, candidate
	return nil
}
