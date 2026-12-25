package app

import (
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/ui"
)

// DropTarget registers a retained control-tree zone. The callback returns a
// typed application message; the native owner never executes this callback.
func (c *Controls[M, Msg]) DropTarget(key string, node *ui.Node, formats DropFormat, onDrop func(Dropped) Msg) *ui.Node {
	if key == "" || node == nil || !scene.ValidDropFormat(formats) || onDrop == nil {
		panic("invalid drop target")
	}
	if c.drops == nil {
		c.drops = map[string]dropBinding[Msg]{}
	}
	if _, exists := c.drops[key]; exists {
		panic("duplicate drop target: " + key)
	}
	c.drops[key] = dropBinding[Msg]{owner: Root(), node: node, formats: formats, action: onDrop}
	return node
}
