package ui

// Editor displays reducer-owned single-line text. The application routes
// text input through the current focus session and updates the next snapshot.
func Editor(value, classes string, focused bool) *Node {
	n := makeNode("input", value, classes)
	if focused {
		n.Caret = len([]rune(value))
	}
	return n
}
