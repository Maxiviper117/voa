package signal

import "testing"

func TestControlledRequestsDoNotPublish(t *testing.T) {
	scope := NewRuntime().Scope()
	defer scope.Dispose()
	var request int
	v, publish := Controlled(scope, 3, func(n int) { request = n })
	v.Update(func(n int) int { return n + 1 })
	if request != 4 || v.Peek() != 3 {
		t.Fatal(request, v.Peek())
	}
	publish(5)
	if request != 4 || v.Peek() != 5 {
		t.Fatal(request, v.Peek())
	}
}
