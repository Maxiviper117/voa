package app

import (
	"fmt"
	transport "github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/ui"
)

func (a *actor[M, Msg]) control(e transport.Event, replay bool) (err error) {
	c := a.controls
	if c == nil || e.Control == nil {
		return fmt.Errorf("missing control frame")
	}
	if e.Seq != 0 {
		if e.Seq <= c.lastSeq {
			return fmt.Errorf("duplicate control input")
		}
		c.lastSeq = e.Seq
	}
	if e.Revision < c.since || e.Revision > a.revision || !c.identity.Matches(c.focus) {
		return fmt.Errorf("stale control scene")
	}
	if e.Control.Input.Kind == scene.AccessibilityClickKind && (e.Revision != a.revision || e.Control.Input.AccessibilityRevision != e.Revision) {
		return fmt.Errorf("stale accessibility frame")
	}
	return a.dispatchControl(e.Control, replay)
}

func (a *actor[M, Msg]) dispatchControl(frame *scene.ControlFrame, replay bool) (err error) {
	c := a.controls
	if c == nil {
		return fmt.Errorf("missing control scope")
	}
	defer func() {
		c.handling = false
		c.messages = nil
		if cause := recover(); cause != nil {
			err = fmt.Errorf("control dispatch: %v", cause)
		}
	}()
	if frame.Bounds != nil {
		count := 0
		walk(c.root, func(*ui.Node) { count++ })
		if count != len(frame.Bounds) {
			return fmt.Errorf("control geometry does not match tree")
		}
		i := 0
		walk(c.root, func(n *ui.Node) { n.Bounds = frame.Bounds[i]; i++ })
	}
	c.handling = true
	var changed bool
	if frame.Input.Kind == scene.AccessibilityClickKind {
		for control, id := range c.accessibility {
			if id == frame.Input.AccessibilityID && id != 0 {
				changed = c.focus.ActivateAccessibility(control, frame.Input.AccessibilityAction, frame.Input.AccessibilityProgress)
				break
			}
		}
		if !changed {
			return fmt.Errorf("accessibility target retired, disabled or canceled")
		}
	} else {
		changed = c.focus.Handle(frame.Input)
	}
	c.handling = false
	if !changed && len(c.messages) == 0 {
		return nil
	}
	if len(c.messages) == 0 {
		var zero Msg
		return a.transition(zero, false, replay)
	}
	for _, msg := range c.messages {
		if err := a.transition(msg, false, replay); err != nil {
			return err
		}
	}
	return nil
}
