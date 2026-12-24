package foundations

import (
	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/demo/organisms"
	"github.com/Maxiviper117/voa/ui"
)

func typography(s *ui.Scope, v *organisms.Preferences) organisms.Panel {
	text := ui.TextInput(s, "Sample text", v.Name, ui.ControlOptions{})
	typePanel := organisms.Panel{Controls: []*ui.Control{text}, Root: molecules.Card("gap-4", "Type specimen", "Edit the text to compare size, family and weight.", text.Root)}
	for _, style := range []string{"text-4xl font-semibold", "text-2xl", "text-base", "text-sm font-mono"} {
		typePanel.Root.Children = append(typePanel.Root.Children, atoms.Mono(style), s.LiveText(v.Name, style+" text-zinc-950"))
	}
	return typePanel
}
func iconsPanel() organisms.Panel {
	icons := molecules.Card("gap-3", "Icon library", "Embedded vector assets at three sizes")
	for _, id := range []string{"lucide/zap", "lucide/search", "heroicons/check", "heroicons/folder", "voa/chevron-down"} {
		icons.Children = append(icons.Children, molecules.Row("gap-5 h-12", ui.Icon(id, "size-4 text-zinc-500"), ui.Icon(id, "size-6 text-zinc-950"), ui.Icon(id, "size-9 text-indigo-600"), atoms.Mono(id)))
	}
	return organisms.Panel{Root: icons}
}
func colorsPanel() organisms.Panel {
	palette := molecules.Card("gap-3", "Theme tokens", "Neutral surfaces and accent colors")
	for _, line := range [][]string{{"zinc-50", "zinc-100", "zinc-200", "zinc-300"}, {"zinc-500", "zinc-700", "zinc-900", "zinc-950"}, {"indigo-300", "indigo-400", "indigo-500", "indigo-600"}} {
		row := ui.Box("flex-row gap-3")
		for _, name := range line {
			row.Children = append(row.Children, ui.Box("flex-1 gap-2", ui.Box("h-16 rounded-md bg-"+name), atoms.Mono(name)))
		}
		palette.Children = append(palette.Children, row)
	}
	return organisms.Panel{Root: palette}
}
