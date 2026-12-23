package app

// Reduce adapts a pure function to Feature.
type Reduce[M, Msg, Out any] func(M, Msg) Step[M, Msg, Out]

// Update computes one transition without invoking the service interpreter.
func (f Reduce[M, Msg, Out]) Update(m M, msg Msg) Step[M, Msg, Out] { return f(m, msg) }
