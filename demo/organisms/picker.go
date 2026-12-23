package organisms

import (
	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/ui"
)

// Picker displays a searchable list and the committed value.
type Picker struct {
	Panel
	Search *ui.SearchPicker
}

// PickerOptions supplies the copy and options for a search panel.
type PickerOptions struct {
	Title, Description, Placeholder, Empty, Prefix string
	Items                                          []behavior.ListOption
}

// NewPicker shares the same selection binding in both search examples.
func NewPicker(s *ui.Scope, selected *ui.Signal[string], opts PickerOptions) (Picker, error) {

	picker, err := ui.NewSearchPicker(s, opts.Placeholder, opts.Items, selected, nil)
	if err != nil {
		return Picker{}, err
	}
	status := s.LiveText(s.Format(selected, func(v string) string {
		if v == "" {
			return opts.Empty
		}
		return opts.Prefix + v
	}), "text-sm font-mono text-zinc-600")
	root := molecules.Card("gap-3", opts.Title, opts.Description, picker.Root, status)
	return Picker{Panel: Panel{Root: root, Controls: picker.Controls}, Search: picker}, nil
}
