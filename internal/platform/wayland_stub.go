//go:build (linux && !nativewayland) || (windows && amd64)

package platform

import "fmt"

func openWaylandRenderer(string, int, int, Renderer) (*Window, *AtlasRenderer, error) {
	return nil, nil, fmt.Errorf("native Wayland host requires Linux and the nativewayland build tag")
}
