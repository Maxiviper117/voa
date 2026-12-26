//go:build !android && (linux || (windows && amd64))

package app

import (
	"context"
	engine "github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/ui"
)

// Run owns the native event pump and render clock until quit or cancellation.
func Run[M, Msg any](parent context.Context, p Program[M, Msg]) error { return run(parent, p, nil) }
func run[M, Msg any](parent context.Context, p Program[M, Msg], test *playback) error {
	return runLoop(parent, p, test, 64, nil)
}

func runLoop[M, Msg any](parent context.Context, p Program[M, Msg], test *playback, capacity int, probe frameProbe) error {
	w, atlas, e := ui.OpenRenderer(p.Window.Title, p.Window.Width, p.Window.Height, p.Window.Renderer)
	if e != nil {
		return e
	}
	r := engine.NewRenderer(w, atlas)
	var playback loopPlayback
	if test != nil {
		playback = test
	}
	return runHostedLoop(parent, p, w, atlas, r, playback, capacity, probe)
}
