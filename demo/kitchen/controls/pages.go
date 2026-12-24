// Package controls composes interactive component pages from shared panels.
package controls

import (
	"fmt"
	"github.com/Maxiviper117/voa/demo/kitchen/layout"
	"github.com/Maxiviper117/voa/demo/organisms"
	"github.com/Maxiviper117/voa/ui"
)

// Inputs projects the same settings into individual component examples.
func Inputs(s *ui.Scope, v *organisms.Preferences, f organisms.Form, t organisms.Toggles, p organisms.Selection) []layout.Page {
	const group = "CONTROLS"
	const ink = "text-xl font-semibold text-indigo-600"
	buttons := layout.Preview("Actions", "Primary, outlined and disabled buttons", f.Save, f.Reset, f.Disabled)
	inputs := layout.Preview("Profile", "Name and email", f.Name, f.Email)
	inputs = layout.Readout(inputs, "LIVE NAME", s.LiveText(v.Name, ink))
	checks := layout.Preview("Notification channels", "Independent, indeterminate and disabled states", t.Alerts, t.Marketing, t.Mixed, t.Disabled)
	switches := layout.Preview("Workspace", "These switches share values with the gallery.", t.AutoSave, ui.Switch(s, "Send email notifications", v.EmailAlerts, ui.ControlOptions{}))
	switches = layout.Readout(switches, "AUTO-SAVE", s.LiveText(s.Format(v.AutoSave, func(on bool) string {
		if on {
			return "Enabled"
		}
		return "Paused"
	}), ink))
	radios := layout.Preview("Appearance", "One active value", p.Light, p.Dark, p.System)
	radios = layout.Readout(radios, "COLOR MODE", s.LiveText(v.Mode, ink))
	selects := layout.Preview("Theme preference", "Open the anchored list.", p.Theme.Control)
	selects = layout.Readout(selects, "COMMITTED CHOICE", s.LiveText(v.Theme, ink))
	slider := layout.Preview("Playback", "Adjust the volume from 0 to 100.", p.Volume)
	slider = layout.Readout(slider, "LEVEL", s.LiveText(s.Format(v.Volume, func(n int) string { return fmt.Sprintf("%d%%", n) }), ink))
	return []layout.Page{
		layout.Example(group, "Buttons", "Bt", "Trigger a model action with the pointer or keyboard.", "ui.ActionButton", "Save and check the status bar.\nReset restores the form defaults.\nTab skips disabled actions.", buttons),
		layout.Example(group, "Text inputs", "Tx", "Edit a profile and watch the live name follow each keystroke.", "ui.TextInput", "Click a field to focus it.\nType a name, then use Backspace.\nSwitch pages and return.", inputs),
		layout.Example(group, "Checkboxes", "Cb", "Explore independent, mixed and disabled selections.", "ui.Checkbox", "Press Space on the mixed box.\nIt resolves to checked.\nTry the disabled option.", checks),
		layout.Example(group, "Switches", "Sw", "Share a boolean between different control styles.", "ui.Switch", "Toggle email notifications.\nOpen Checkboxes to see the\nsame setting as a checkbox.", switches),
		layout.Example(group, "Radio groups", "Ra", "Move through mutually exclusive choices.", "ui.Radio", "Focus a choice and use arrows.\nTab leaves the group in one step.", radios),
		layout.Example(group, "Select", "Se", "Compare highlighted options with a committed selection.", "ui.Select", "Open the list and type L.\nEnter accepts the highlighted item.\nEscape closes without selecting.", selects),
		layout.Example(group, "Sliders & drag", "Sl", "Compare direct manipulation with keyboard increments.", "ui.Slider", "Drag the thumb, then press Escape\nto restore its starting value.\nUse arrows for smaller changes.", slider),
	}
}
