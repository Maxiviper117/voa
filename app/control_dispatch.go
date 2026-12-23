package app

import (
	"fmt"
	transport "github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/ui"
)

func (a *actor[M, Msg]) control(e transport.Event, replay bool) (err error) {
	c := a.controls
	if c == nil || e.Revision != a.revision {
		return fmt.Errorf("stale control scene")
	}
	defer func() {
		c.handling = false
		c.messages = nil
		if cause := recover(); cause != nil {
			err = fmt.Errorf("control dispatch: %v", cause)
		}
	}()
	if e.Control.Bounds != nil {
		i := 0
		walk(c.root, func(n *ui.Node) { n.Bounds = e.Control.Bounds[i]; i++ })
	}
	c.handling = true
	changed := c.focus.Handle(e.Control.Input)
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
