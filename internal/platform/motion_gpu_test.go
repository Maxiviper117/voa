//go:build !android && !nativeonly && sdl3gpu && (linux || (windows && amd64))

package platform

import "testing"

func TestMotionGeometryCacheIdentity(t *testing.T) {
	a, b := new(Node), new(Node)
	g := motionGPU{valid: true, nodes: []*Node{a, b}}
	poses := []LayerPose{{Node: a, Angle: .7}, {Node: b, X: 98, Opacity: .3}}
	if !g.matches(poses) {
		t.Fatal("pose-only changes must reuse geometry")
	}
	if g.matches(poses[:1]) {
		t.Fatal("removed layer reused old draws")
	}
	poses[0], poses[1] = poses[1], poses[0]
	if g.matches(poses) {
		t.Fatal("reordered layers reused old draw order")
	}
	g.invalidate()
	if g.matches(nil) {
		t.Fatal("invalidated scene reused old geometry")
	}
}
