//go:build !android && (nativeonly || !legacysdl || sdl3gpu) && (linux || (windows && amd64))

package platform

import (
	"fmt"
	"time"
)

// ExperimentalDamageStats records the experimental software compositor work.
type ExperimentalDamageStats struct {
	Frames, FullFrames, ScrollReuse, DirtyFrames, TranslatedFrames int
	PixelsRerasterized, CommandsDrawn, CommandsConsidered          int64
	Raster, Copy, Present                                          time.Duration
}
type experimentalDamage struct{}

func (*experimentalDamage) close()                  {}
func (*experimentalDamage) invalidate()             {}
func (*experimentalDamage) prepare(*Node)           {}
func (*experimentalDamage) note(Rect)               {}
func (*experimentalDamage) usable([]LayerPose) bool { return false }

// EnableExperimentalDamage reports that the software-only experiment is unavailable.
func (*AtlasRenderer) EnableExperimentalDamage() error {
	return fmt.Errorf("experimental SDL2 path only")
}

// ExperimentalScrollBy is unused by the GPU build.
func (*AtlasRenderer) ExperimentalScrollBy(int) {}

// ExperimentalDamageMetrics returns zero counters for the unsupported backend.
func (*AtlasRenderer) ExperimentalDamageMetrics() ExperimentalDamageStats {
	return ExperimentalDamageStats{}
}
func (*AtlasRenderer) experimentalDamageFrame([]LayerPose, string) (AtlasStats, error) {
	return AtlasStats{}, fmt.Errorf("unsupported")
}
