package ui

type Overlay struct {
	Root     *Node
	Controls []*Control
}

func (o Overlay) Open(f *FocusScope, onClose func()) {
	if f == nil || f.OverlayOpen() {
		return
	}
	f.onClose = onClose
	f.ShowOverlay(o.Root, o.Controls...)
}
func Dialog(title, description string, buttons ...*Control) Overlay {
	nodes := []*Node{Text(title, "text-xl font-semibold text-zinc-950"), Text(description, "text-sm text-zinc-500")}
	var actions []*Node
	for _, c := range buttons {
		actions = append(actions, c.Root)
	}
	nodes = append(nodes, Box("flex-row items-center justify-end gap-2", actions...))
	return Overlay{Box("items-center justify-center", Box("w-[420px] bg-white rounded-xl border border-zinc-300 p-6 gap-4", nodes...)), buttons}
}
