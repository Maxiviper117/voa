// Package foundations demonstrates the building blocks behind kitchen controls.
package foundations

import (
	"github.com/Maxiviper117/voa/demo/kitchen/layout"
	"github.com/Maxiviper117/voa/demo/organisms"
	"github.com/Maxiviper117/voa/ui"
)

// Pages returns the catalog of visual primitives and reactive examples.
func Pages(s *ui.Scope, v *organisms.Preferences) []layout.Page {
	const group = "FOUNDATIONS"
	return []layout.Page{
		layout.Example(group, "Signals", "Sg", "See a derived label and a visual effect respond together.", "Scope.Effect", "Adjust the source value.\nThe number doubles and the bar\ntracks the same percentage.", projection(s)),
		layout.Example(group, "Typography", "Aa", "Compare proportional and monospaced text using the same live value.", "ui.Text • Scope.LiveText", "Enter a sample such as office 123.\nThe four specimens share the\nprofile name from Text inputs.", typography(s, v)),
		layout.Example(group, "Icons", "Ic", "Compare embedded monochrome icons and their utility classes.", "ui.Icon", "Each row uses one SVG mask.\nSizes are 16, 24 and 36 pixels.\nThe foreground supplies its color.", iconsPanel()),
		layout.Example(group, "Colors", "Co", "Inspect named utility colors on a light canvas.", "style.ParseClasses", "Use bg- for surfaces, text- for ink\nand border- for outlines.\nCompare the same hue by shade.", colorsPanel()),
		layout.Example(group, "Layout", "Ly", "Adjust spacing while comparing fixed and flexible columns.", "ui.Box", "Drag the spacing control.\nThe center column absorbs\nthe remaining width.", spacing(s)),
		layout.Example(group, "Style slots", "St", "Restyle a control without changing its interaction behavior.", "ui.Styles", "Toggle any of the three controls.\nThe two checks share a value.\nTab to see their focus rings.", slots(s, v)),
		layout.Example(group, "Motion", "Mo", "Scrub a shared clock to compare a spring with two timed transitions.", "motion.Engine", "Drag from 0 to 1,000 ms.\nWatch the spring overshoot.\nThe other tracks stop at 800 ms.", tracks(s)),
	}
}
