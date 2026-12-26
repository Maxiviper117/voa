//go:build android || (!linux && (!windows || !amd64))

package app

import (
	"context"
	"fmt"
)

// Run requires the native Activity/window launcher on hosted targets.
// A launcher binds native adapters and calls RunHosted on its owner thread.
func Run[M, Msg any](parent context.Context, p Program[M, Msg]) error {
	return fmt.Errorf("native host must be supplied by the platform launcher; use RunHosted")
}
