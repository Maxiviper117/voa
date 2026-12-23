package organisms

import (
	"fmt"
	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/ui"
)

// VirtualList mounts only the visible rows.
type VirtualList struct {
	Panel
	Offset     *ui.Signal[float64]
	Next, Jump *ui.Control
	List       *ui.Node
}

// NewVirtualList shows a five-row viewport over a thousand logical rows.
func NewVirtualList(s *ui.Scope, offset *ui.Signal[float64]) (VirtualList, error) {
	var p VirtualList
	outline := molecules.Outline()
	vr := make([]behavior.VirtualRow, 1000)
	for i := range vr {
		vr[i] = behavior.VirtualRow{Key: fmt.Sprintf("item-%04d", i+1), Size: 32}
	}
	virtual, e := behavior.NewVirtualizer(vr, 0)
	if e != nil {
		return p, e
	}

	list := ui.Box("gap-0")
	rangeText := atoms.Mono("")

	s.Effect(func(r ui.Read) {
		window := virtual.Window(offset.Get(r), 160)
		list.Children = nil
		for _, v := range window.Items {
			bg := "bg-white"
			if v.Index%2 == 0 {
				bg = "bg-zinc-50"
			}
			list.Children = append(list.Children,
				ui.Box("h-8 "+bg+" px-2 flex-row items-center justify-between",
					ui.Text(v.Key, "text-sm text-zinc-950"),
					atoms.Mono(fmt.Sprintf("%04d", v.Index+1))))
		}

		rangeText.Label = fmt.Sprintf("Rows %d–%d / 1,000 · %d mounted", window.Start+1, window.End, len(list.Children))
	})
	next := ui.ActionButton(s, "Next 5", func() { offset.Set(min(virtual.Total()-160, offset.Peek()+160)) }, outline)
	prev := ui.ActionButton(s, "Previous", func() { offset.Set(max(0, offset.Peek()-160)) }, outline)
	jump := ui.ActionButton(s, "Jump 500", func() {
		if x, ok := virtual.ScrollTo("item-0500", offset.Peek(), 160); ok {
			offset.Set(x)
		}
	}, outline)

	p.Next, p.Jump, p.List, p.Offset = next, jump, list, offset
	p.Root = molecules.Card("gap-3", "Virtual list", "1,000 logical rows; only the visible window is mounted.",
		molecules.Row("gap-2", p.add(prev), p.add(next), p.add(jump)), rangeText, list)
	return p, nil
}
