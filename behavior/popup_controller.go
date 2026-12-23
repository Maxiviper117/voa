package behavior

// PopupResult is delivered exactly once via a buffered channel; the application
// thread never blocks on presentation or an awaiting caller.
type PopupResult[T any] struct {
	Value    T
	Accepted bool
	Reason   PopupCloseReason
}

// PopupController coordinates a pending popup result with the request that opened it.
type PopupController[T any] struct {
	token  uint64
	active chan PopupResult[T]
}

// Begin returns a token and result channel unless another request is pending.
func (c *PopupController[T]) Begin() (uint64, <-chan PopupResult[T], bool) {
	if c.active != nil {
		return 0, nil, false
	}
	c.token++
	c.active = make(chan PopupResult[T], 1)
	return c.token, c.active, true
}

// Resolve delivers one result and closes the channel if the token is current.
func (c *PopupController[T]) Resolve(token uint64, result PopupResult[T]) bool {
	if c.active == nil || token != c.token {
		return false
	}
	c.active <- result
	close(c.active)
	c.active = nil
	return true
}

// Cancel resolves the matching request with a close reason.
func (c *PopupController[T]) Cancel(token uint64, reason PopupCloseReason) bool {
	return c.Resolve(token, PopupResult[T]{Reason: reason})
}
