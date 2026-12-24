package organisms

import (
	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/ui"
)

// Tabs displays content driven by one shared signal.
type Tabs struct {
	Panel
	Details  *ui.Control
	Selected *ui.Signal[string]
}

// NewTabs builds the segmented navigation example.
func NewTabs(s *ui.Scope) Tabs {
	var p Tabs
	selected := s.State("Overview")
	tabStyle := ui.ControlOptions{Styles: ui.Styles{Instance: ui.Classes{"root": "bg-zinc-100 text-zinc-600 border-zinc-100 checked:bg-white checked:text-zinc-950 checked:border-zinc-200 hover:bg-zinc-200 h-8"}}}
	tab1 := ui.ChoiceButton(s, "Overview", "Overview", selected, tabStyle)
	p.Details = ui.ChoiceButton(s, "Details", "Details", selected, tabStyle)
	tabContent := s.LiveText(s.Format(selected, func(v string) string {
		if v == "Overview" {
			return "A native, reactive UI."
		}
		return "Rendered with SDL and a glyph atlas."
	}), "text-sm text-zinc-600")

	p.Selected = selected
	p.Root = molecules.Card("gap-2.5", "Tabs", "Use the arrow keys to switch views.",
		ui.Box("flex-row bg-zinc-100 rounded-lg p-1 gap-1", p.add(tab1), p.add(p.Details)),
		ui.Box("bg-zinc-50 border border-zinc-200 rounded-md p-4 gap-2",
			s.LiveText(selected, "text-base text-zinc-950 font-semibold"), tabContent))
	return p
}

// Shortcuts keeps the disclosure trigger and its expandable content together.
type Shortcuts struct {
	Panel
	Trigger *ui.Control
	Open    *ui.Signal[bool]
}

// NewShortcuts builds the keyboard reference.
func NewShortcuts(s *ui.Scope) Shortcuts {
	opened := s.State(true)
	disclosure, disclosureRoot := ui.Disclosure(s, "Keyboard shortcuts", opened,
		ui.Box("bg-zinc-50 border border-zinc-200 p-3 rounded-md gap-1",
			atoms.Caption("SPACE / ENTER"),
			atoms.Note("Activate focused controls"),
			atoms.Caption("TAB / SHIFT + TAB"),
			atoms.Note("Navigate controls")),
		molecules.Outline())

	return Shortcuts{Panel: Panel{Root: molecules.Card("gap-2.5", "Disclosure", "Content enters and leaves the focus tree.", disclosureRoot), Controls: []*ui.Control{disclosure}}, Trigger: disclosure, Open: opened}
}

// Confirmation owns a modal with a separate focus sequence.
type Confirmation struct {
	Panel
	Open, Confirm, Cancel *ui.Control
}

// NewConfirmation calls onConfirm before dismissing the dialog.
func NewConfirmation(s *ui.Scope, focus func() *ui.FocusScope, onConfirm func()) Confirmation {
	var p Confirmation
	p.Confirm = ui.ActionButton(s, "Confirm", func() { onConfirm(); focus().CloseOverlay() }, ui.ControlOptions{})
	p.Cancel = ui.ActionButton(s, "Cancel", func() { focus().CloseOverlay() }, molecules.Outline())
	dialog := ui.Dialog("Save your preferences?", "Your settings will be applied to this workspace.", p.Cancel, p.Confirm)
	p.Open = ui.ActionButton(s, "Open dialog", func() { dialog.Open(focus(), nil) }, molecules.Outline())
	p.Root = molecules.Card("gap-2.5", "Overlay", "Modal focus containment and restoration.", p.add(p.Open),
		atoms.Note("Open a real modal, navigate with Tab."), atoms.Note("Escape dismisses it."),
		ui.Box("bg-zinc-50 rounded-md border border-zinc-200 p-3 gap-1",
			atoms.Caption("STYLE SYSTEM"),
			atoms.Note("Defaults → theme → variant → instance")))
	return p
}
