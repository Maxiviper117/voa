package ui

import "github.com/Maxiviper117/voa/style"

type Color = style.Color
type Style = style.Style

func ParseClasses(class string) (Style, error) { return style.ParseClasses(class) }

func namedColor(name string) Color { c, _ := style.NamedColor(name); return c }
