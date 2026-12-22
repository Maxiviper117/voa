# Voa motion and canvas behaviors

Renderer-independent, deterministic building blocks. Time is supplied by the
app; no DOM, goroutine timers, OS accessibility or pointer event side effects.

| UI SDK helper | Voa API |
|---|---|
| bindPanel | BindPanel / Panel.SetOpen, Measure, Advance, with focus recovery callback |
| hiddenAttrs | HiddenAttrs, semantic HiddenState (visible, mounted, interactive, searchable) |
| bindFindable | BindFindable / Findable.Find, with explicit matching/reveal callbacks |
| supportsHiddenUntilFound | SupportsHiddenUntilFound (false; no native browser search capability); app Findable is available |
| animateIn, animateOut | AnimateIn / AnimateOut, Presence.Advance (advance using caller clock), cancellation, reversal, reduced-motion |
| createVelocityTracker | CreateVelocityTracker, Add, Velocity, Reset; duration window and monotonic samples |
| projectDistance | ProjectDistance, analytic exponential damping |
| solveSpring | SolveSpring delegates to existing analytic Voa motion engine |
| rubberBand | RubberBand, bounded continuous outside-range resistance |
| sectorOf | SectorOf, angular sectors with a dead zone |
| createViewport | CreateViewport, PanBy, ZoomAt/ZoomBy, Fit, WorldToScreen/ScreenToWorld, VisibleWorld |
| createConnect | CreateConnect, Begin, Move, Highlight, Step, Commit, Cancel, SetPorts, Remove, Connections |
| connectMessage | ConnectMessage, plain semantic announcement text for app/OS adapter |

Presence handles mounting and interaction independently; exiting panels cease
interaction before disappearing, and closing moves focus through a caller
callback if focus was within the panel. Replacement/cancellation suppresses
obsolete completions. Connect uses stable port IDs rather than positional
indices, validates topology atomically, and requires caller-supplied domain
rules (e.g. graph acyclicity, port direction/type). No browser hidden-until-found,
CSS event binding, actual native screen-reader announcement or UI composition is
claimed by these pure APIs. Render adapters consume geometry, presence and
semantic state. The native platform bridge must add pointer and keyboard event
capture and app-specific accessible announcements.
