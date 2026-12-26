//go:build android || (!linux && (!windows || !amd64))

package render

// Portable builds expose only the native host/painter contract.
type desktopAccess struct{}
