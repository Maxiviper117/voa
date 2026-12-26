//go:build !android && (linux || (windows && amd64))

package platform

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"time"
)

// Go's monotonic clock is independent of the window host.
type motionClock time.Time

func (start motionClock) elapsed() time.Duration { return time.Since(time.Time(start)) }

// motionFrame animates non-overlapping layer roots from cached vertices.
// Frame(root,true,...) must be called when layout/style/content changes.
func (a *AtlasRenderer) motionFrame(poses []LayerPose, shot string) (AtlasStats, error) {
	// Resolve after checkDrawable, so monitor changes cannot reuse offsets
	// in the old pixel space for newly rebuilt physical geometry.
	if f := a.w.Metrics().Scale; f != 1 {
		poses = append([]LayerPose(nil), poses...)
		for i := range poses {
			if poses[i].Logical {
				poses[i].X *= f
				poses[i].Y *= f
			}
		}
	}
	if a.w.vulkan == nil && a.own == nil && a.expDamage.usable(poses) {
		return a.experimentalDamageFrame(poses, shot)
	}
	a.expDamage.invalidate()

	st := AtlasStats{}
	if !a.ready {
		return st, fmt.Errorf("prepare a scene first")
	}
	start := motionClock(time.Now())
	var spans, textSpans []vertexSpan
	var preciseMotion bool
	for _, p := range poses {
		if p.Node == nil || p.Scale < 0 {
			return st, fmt.Errorf("invalid pose")
		}
		r, ok := a.solidRanges[p.Node]
		if !ok {
			return st, fmt.Errorf("unprepared layer")
		}
		if a.own == nil {
			for _, other := range spans {
				if r.Start < other.End && other.Start < r.End {
					return st, fmt.Errorf("overlapping or nested motion layers unsupported")
				}
			}
		}
		spans = append(spans, r)
		preciseMotion = preciseMotion || a.rerasterShapePose(p)

		tr := a.texturedRanges[p.Node]
		if a.own == nil {
			for _, other := range textSpans {
				if tr.Start < other.End && other.Start < tr.End {
					return st, fmt.Errorf("nested text layer unsupported")
				}
			}
		}
		textSpans = append(textSpans, tr)
	}
	if a.own != nil {
		if err := a.drawOwnMotion(poses, spans, textSpans, &st, start); err != nil {
			return st, err
		}
	} else if a.w.vulkan != nil && !a.vkGeometry.reference {
		if err := a.drawVulkanMotion(poses, spans, textSpans, &st, start, shot); err != nil {
			return st, err
		}
	} else if !preciseMotion && !a.blend.enabled() && a.gpu.enabled(a.w) {
		if err := a.drawGPU(poses, spans, textSpans, &st, start); err != nil {
			return st, err
		}
	} else {
		a.motionSolid = append(a.motionSolid[:0], a.solid...)
		a.motionText = append(a.motionText[:0], a.textured...)
		for i, p := range poses {
			if !a.rerasterShapePose(p) {
				applyPose(a.motionSolid, spans[i], p)
			}
			applyPose(a.motionText, textSpans[i], p)
		}
		st.Prepare = start.elapsed()

		rasterStart := motionClock(time.Now())
		a.vkGeometry.capture = shot != ""
		if err := a.beginGeometry(); err != nil {
			return st, err
		}
		draw := func(textured bool, v []rendergeo.Vertex, i []rendergeo.Index) error {
			if len(v) == 0 || len(i) == 0 {
				return nil
			}
			if err := a.drawGeometry(textured, v, i); err != nil {
				return err
			}
			st.GeometryCalls++
			return nil
		}
		if err := draw(false, a.motionSolid, staticIndices(a.solidIndices, spans)); err != nil {
			return st, err
		}
		if err := draw(true, a.motionText, staticIndices(a.texturedIndices, textSpans)); err != nil {
			return st, err
		}
		// Draw each moving sibling layer as shape then glyphs so intersecting cards occlude correctly.
		for i, r := range spans {
			if a.rerasterShapePose(poses[i]) {
				v, indices := a.coveragePose(poses[i])
				if err := draw(false, v, indices); err != nil {
					return st, err
				}
			} else if err := draw(false, a.motionSolid, a.solidIndices[r.IndexStart:r.IndexEnd]); err != nil {
				return st, err
			}
			tr := textSpans[i]
			if err := draw(true, a.motionText, a.texturedIndices[tr.IndexStart:tr.IndexEnd]); err != nil {
				return st, err
			}
		}
		if a.blend.enabled() {
			st.RasterQueue = rasterStart.elapsed()
		}
		if err := a.finishGeometry(&st); err != nil {
			return st, err
		}
	}
	if a.w.vulkan != nil {
		if !st.Deferred && shot != "" {
			if err := a.w.captureVulkan(shot); err != nil {
				return st, err
			}
		}
		st.Submit = start.elapsed() - st.Prepare
		return st, nil
	}
	if a.w.cpuPresent != nil {
		if !st.Deferred && shot != "" {
			if err := a.w.cpuPresent.capture(shot, a.w.Width, a.w.Height); err != nil {
				return st, err
			}
		}
		st.Submit = start.elapsed() - st.Prepare
		return st, nil
	}
	if err := a.presentLegacy(shot, &st); err != nil {
		return st, err
	}
	st.Submit = start.elapsed() - st.Prepare
	return st, nil
}

// prepareMotionScene caches the base geometry used by subsequent motion frames.
func (a *AtlasRenderer) prepareMotionScene(root *Node) (AtlasStats, error) {
	defer a.withScaledStyles(root)()
	a.expDamage.prepare(root)

	a.gpu.invalidate()
	a.vkGeometry.invalidate()
	if a.own != nil {
		a.own.InvalidateStatic()
	}
	a.stats = AtlasStats{}
	t := time.Now()
	if err := a.measure(root); err != nil {
		return a.stats, err
	}
	root.Layout(Rect{X: 0, Y: 0, W: float64(a.w.Width), H: float64(a.w.Height)})
	a.stats.Layout = time.Since(t)
	t = time.Now()
	a.solid = a.solid[:0]
	a.solidIndices = a.solidIndices[:0]
	a.solidRanges = map[*Node]vertexSpan{}
	a.resetShapeClipping()
	a.shapeCoverage.Group = 0
	a.shapes(root)
	a.textured = a.textured[:0]
	a.texturedIndices = a.texturedIndices[:0]
	a.texturedRanges = map[*Node]vertexSpan{}
	if a.own != nil {
		a.own.ResetRefs()
	}
	if err := a.contents(root); err != nil {
		return a.stats, err
	}
	a.stats.Prepare = time.Since(t)
	a.ready = true
	return a.stats, nil
}
