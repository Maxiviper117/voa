package app

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/ui"
	"sort"
	"time"
)

// assignDropTargets resolves stable identity only for mounted, visible nodes.
// Removing and later reinserting the same key creates a distinct generation.
func (a *actor[M, Msg]) assignDropTargets(v *View[Msg], root *ui.Node, tree Tree) error {
	if len(v.drops) == 0 {
		return nil
	}
	nodes := map[*ui.Node]bool{}
	walk(root, func(n *ui.Node) { nodes[n] = true })
	seen := map[*ui.Node]bool{}
	keys := make([]string, 0, len(v.drops))
	for key := range v.drops {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		d := v.drops[key]
		if !nodes[d.node] {
			delete(v.drops, key)
			continue
		}
		if seen[d.node] || !tree.Live(d.owner) {
			return fmt.Errorf("invalid drop zone %q", key)
		}
		seen[d.node] = true
		if a.view != nil {
			if old, ok := a.view.drops[key]; ok && old.owner == d.owner && old.formats == d.formats {
				d.id, d.since = old.id, old.since
			}
		}
		if d.id == 0 {
			a.nextDropID++
			if a.nextDropID == 0 {
				return fmt.Errorf("drop generation exhausted")
			}
			d.id, d.since = a.nextDropID, a.revision+1
		}
		v.drops[key] = d
		b := v.bindings[d.node]
		b.DropID, b.DropFormats = d.id, d.formats
		v.bindings[d.node] = b
	}
	return nil
}

func (a *actor[M, Msg]) resolveDrop(e scene.DropEvent) (Msg, bool) {
	return a.resolveDropAt(e, time.Now())
}
func (a *actor[M, Msg]) resolveDropAt(e scene.DropEvent, now time.Time) (Msg, bool) {
	var zero Msg
	if (!e.Expires.IsZero() && !now.Before(e.Expires)) || !scene.ValidDropData(e) || e.Revision > a.revision || a.view == nil || e.Serial <= a.lastDropSerial {
		return zero, false
	}
	for _, d := range a.view.drops {
		if d.id == e.ID && e.Revision >= d.since && d.formats&e.Format != 0 && a.tree.Live(d.owner) {
			a.lastDropSerial = e.Serial
			return d.action(Dropped{Format: e.Format, Text: e.Text, Files: append([]string(nil), e.Files...)}), true
		}
	}
	return zero, false
}
