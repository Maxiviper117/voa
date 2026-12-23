package organisms

import (
	"github.com/Maxiviper117/voa/ui"
)

// Panel pairs a subtree with the controls it contributes to the page.
// Popup controls belong to their overlay and stay out of this list.
type Panel struct {
	Root     *ui.Node
	Controls []*ui.Control
}

func (p *Panel) add(c *ui.Control) *ui.Node {
	p.Controls = append(p.Controls, c)
	return c.Root
}
