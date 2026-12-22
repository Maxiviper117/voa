package behavior

// UndoStack keeps a bounded sequence of values with an undo and redo cursor.
type UndoStack[T comparable] struct {
	values       []T
	index, limit int
}

// NewUndoStack seeds the history with initial and retains at least one value.
func NewUndoStack[T comparable](initial T, limit int) *UndoStack[T] {
	if limit < 1 {
		limit = 1
	}
	return &UndoStack[T]{values: []T{initial}, limit: limit}
}

// Current returns the value at the undo cursor.
func (u *UndoStack[T]) Current() T { return u.values[u.index] }

// Record appends a distinct value and discards any redo branch.
func (u *UndoStack[T]) Record(v T) bool {
	if u.Current() == v {
		return false
	}
	u.values = append(u.values[:u.index+1], v)
	if n := len(u.values) - u.limit; n > 0 {
		u.values = append([]T(nil), u.values[n:]...)
	}
	u.index = len(u.values) - 1
	return true
}

// Undo moves back one entry and reports whether the cursor moved.
func (u *UndoStack[T]) Undo() (T, bool) {
	if u.index == 0 {
		return u.Current(), false
	}
	u.index--
	return u.Current(), true
}

// Redo moves forward one entry and reports whether the cursor moved.
func (u *UndoStack[T]) Redo() (T, bool) {
	if u.index+1 >= len(u.values) {
		return u.Current(), false
	}
	u.index++
	return u.Current(), true
}
