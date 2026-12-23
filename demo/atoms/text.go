package atoms

import (
	"github.com/Maxiviper117/voa/ui"
)

// Note renders supporting text in a light panel.
func Note(text string) *ui.Node { return ui.Text(text, "text-sm text-zinc-500") }

// Caption labels a group of controls.
func Caption(text string) *ui.Node { return ui.Text(text, "text-xs font-semibold text-zinc-600") }

// Mono renders a small monospaced readout.
func Mono(text string) *ui.Node { return ui.Text(text, "text-xs font-mono text-zinc-500") }

// Label renders supporting text on a dark background.
func Label(text string) *ui.Node { return ui.Text(text, "text-sm text-slate-400") }

// Eyebrow labels a dark panel.
func Eyebrow(text string) *ui.Node { return ui.Text(text, "text-xs font-semibold text-slate-400") }
