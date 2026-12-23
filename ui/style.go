package ui

import "github.com/Maxiviper117/voa/style"

// Color represents a packed color in a resolved view style.
type Color = style.Color

// Style contains the resolved layout and paint properties of a view.
type Style = style.Style

// ParseClasses resolves a utility class list into a concrete style.
func ParseClasses(class string) (Style, error) { return style.ParseClasses(class) }

func namedColor(name string) Color { c, _ := style.NamedColor(name); return c }
