//go:build !android && ((linux && !nativewayland) || (windows && amd64))

package platform

import "fmt"

func waylandCompiled() bool { return false }

func openWaylandRenderer(string, int, int, Renderer) (*Window, *AtlasRenderer, error) {
	return nil, nil, fmt.Errorf("native Wayland host requires Linux and the nativewayland build tag")
}
