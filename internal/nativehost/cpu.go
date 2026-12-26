package nativehost

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"slices"
	"time"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/display"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"github.com/Maxiviper117/voa/internal/scene"
)

// CPUState is a coherent native surface epoch snapshot. Redraw is a
// native exposure/invalidation request, latched until a successful submit.
type CPUState struct {
	Metrics           display.Metrics
	Epoch             uint64
	Available, Redraw bool
}

// CPUDrawable is the actual native surface boundary. SyncCPU snapshots and
// commits the render-owner metrics for an epoch; no current drawable is a
// normal lifecycle state. SubmitCPU returns actual transferred pixels and
// whether the completed frame belongs to the admitted epoch.
// A stale/deferred post is not accepted and returns presented=false.
type CPUDrawable interface {
	SyncCPU() CPUState
	SubmitCPU(uint64, *ownraster.Surface, []image.Rectangle) (pixels int, presented bool, err error)
}

// CPUPainter prepares actual scene nodes with the shared production CPU
// renderer and gates presentation on the current native surface epoch.
type CPUPainter struct {
	target                            CPUDrawable
	fonts                             rendergeo.SceneFonts
	scene                             *rendergeo.CPUScene
	root                              *scene.Node
	metrics                           display.Metrics
	epoch                             uint64
	available, needPrepare, forceFull bool
	lastPoses                         []rendergeo.LayerPose
	presented                         bool
}

// NewCPUPainter binds the native surface adapter and native font-only provider.
// The first surface may be attached after construction.
func NewCPUPainter(target CPUDrawable, fonts rendergeo.SceneFonts) (*CPUPainter, error) {
	if target == nil || fonts == nil {
		return nil, fmt.Errorf("missing CPU surface or font provider")
	}
	return &CPUPainter{target: target, fonts: fonts, forceFull: true, needPrepare: true}, nil
}

// Close discards render-owned resources. Native surface ownership is retained
// by the Window host and closed independently after its painter.
func (p *CPUPainter) Close() {
	p.scene = nil
	p.root = nil
	p.fonts = nil
	p.target = nil
	clear(p.lastPoses)
	p.lastPoses = nil
}

// SyncDrawable adopts a new native surface epoch without requesting an OS
// resize. A missing surface leaves the last geometry private and deferred.
func (p *CPUPainter) SyncDrawable() error {
	if p.target == nil {
		return fmt.Errorf("CPU painter closed")
	}
	state := p.target.SyncCPU()
	m, epoch := state.Metrics, state.Epoch
	if !state.Available {
		p.available = false
		p.presented = false
		p.forceFull = true
		return nil
	}
	if epoch < p.epoch {
		return fmt.Errorf("native CPU drawable epoch regressed")
	}
	if epoch == 0 || !display.ValidScale(m.Scale) || m.PixelWidth <= 0 || m.PixelHeight <= 0 {
		return fmt.Errorf("invalid native CPU drawable")
	}
	if p.epoch != epoch || p.metrics != m || !p.available {
		p.presented = false
		p.forceFull = true
		p.needPrepare = true
		if p.scene == nil {
			s, e := rendergeo.NewCPUScene(m.PixelWidth, m.PixelHeight, p.fonts)
			if e != nil {
				return e
			}
			p.scene = s
		} else if m.PixelWidth != p.metrics.PixelWidth || m.PixelHeight != p.metrics.PixelHeight {
			if e := p.scene.Resize(m.PixelWidth, m.PixelHeight); e != nil {
				return e
			}
		}
	}
	if state.Redraw {
		p.forceFull = true
		p.presented = false
	}
	p.metrics, p.epoch, p.available = m, epoch, true
	return nil
}

// RecreateDrawable rechecks the host-owned logical size. A newer native
// resize can arrive between the snapshot and Apply; never resize back to
// stale dimensions. The newest committed metrics always win.
func (p *CPUPainter) RecreateDrawable(width, height int) error {
	if width <= 0 || height <= 0 {
		return fmt.Errorf("invalid logical drawable size")
	}
	return p.SyncDrawable()
}
func (p *CPUPainter) prepare() (AtlasStats, error) {
	if !p.available {
		return AtlasStats{Deferred: true}, nil
	}
	start := time.Now()
	e := p.scene.Prepare(p.root, p.metrics.Scale)
	if e == nil {
		p.needPrepare = false
		p.presented = false
	}
	return AtlasStats{Prepare: time.Since(start)}, e
}

// PrepareMotionScene adopts the newest mounted root; if the surface retires
// mid-application the newest scene is retained for the next admitted epoch.
func (p *CPUPainter) PrepareMotionScene(root *scene.Node) (AtlasStats, error) {
	if root == nil {
		return AtlasStats{}, fmt.Errorf("missing scene")
	}
	p.root = root
	p.needPrepare = true
	p.presented = false
	if e := p.SyncDrawable(); e != nil {
		return AtlasStats{}, e
	}
	return p.prepare()
}

// MotionFrame uses the same retained raster for every native surface. Failed
// or stale transfer retains full damage for the next successful attempt;
// rendering once without posting never clears the presentation barrier.
func (p *CPUPainter) MotionFrame(poses []rendergeo.LayerPose, shot string) (AtlasStats, error) {
	if e := p.SyncDrawable(); e != nil {
		return AtlasStats{}, e
	}
	if !p.available {
		return AtlasStats{Deferred: true}, nil
	}
	if p.root == nil {
		return AtlasStats{}, fmt.Errorf("CPU scene not prepared")
	}
	st := AtlasStats{}
	if p.needPrepare {
		var e error
		st, e = p.prepare()
		if e != nil {
			return st, e
		}
	}
	if p.presented && !p.forceFull && shot == "" && slices.Equal(p.lastPoses, poses) {
		return st, nil
	}
	start := time.Now()
	rendered, e := p.scene.Render(poses)
	if e != nil {
		return st, e
	}
	st.RasterEnd = time.Since(start)
	st.TileReplay = st.RasterEnd
	st.DirtyTiles = rendered.Tiles
	if rendered.Full {
		st.FullRepaint = 1
	}
	damage := rendered.Dirty
	surface := p.scene.Frame().Canvas().Surface
	if p.forceFull {
		damage = []image.Rectangle{image.Rect(0, 0, surface.W, surface.H)}
		st.FullRepaint = 1
	}
	start = time.Now()
	pixels, posted, e := p.target.SubmitCPU(p.epoch, surface, damage)
	st.Present = time.Since(start)
	st.DirtyPixels = pixels
	st.PresentationBytes = pixels * 4
	if posted && (pixels < 0 || pixels > surface.W*surface.H) {
		p.forceFull = true
		p.presented = false
		return AtlasStats{}, fmt.Errorf("invalid native CPU transfer count")
	}
	if e != nil || !posted {
		p.forceFull = true
		p.presented = false
		st.Deferred = !posted && e == nil
		return st, e
	}
	p.forceFull = false
	p.presented = true
	clear(p.lastPoses)
	p.lastPoses = append(p.lastPoses[:0], poses...)
	if shot != "" {
		file, e := os.Create(shot)
		if e != nil {
			return st, e
		}
		err := png.Encode(file, surface.Image())
		closeErr := file.Close()
		if err != nil {
			return st, err
		}
		if closeErr != nil {
			return st, closeErr
		}
	}
	return st, nil
}

// IMECaret returns the physical candidate rect from the same presented font
// provider and scaled scene geometry.
func (p *CPUPainter) IMECaret(n *scene.Node) scene.Rect {
	if p.scene == nil {
		return scene.Rect{}
	}
	return p.scene.IMECaret(n)
}

var _ Painter = (*CPUPainter)(nil)
