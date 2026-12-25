# Voa

**Native, reactive Go interfaces.** Voa (Portuguese for “fly”) is an experimental
UI framework with signal-driven state, utility-first styling, native rendering,
typed behaviors, and an opt-in semantic agent API. No embedded browser is
required.

> Early prototype. Tested on Linux/SDL2 with OpenGL using Mesa llvmpipe.
> Not yet a production-ready cross-platform framework.

## Try it

Requires Go 1.27+, a C compiler and native libraries. On Ubuntu/Debian with
a desktop session:

```sh
sudo apt install build-essential libsdl2-dev libcairo2-dev libharfbuzz-dev librsvg2-dev libglib2.0-dev
go run ./cmd/kitchen
go run ./cmd/behaviorlab
```

Headless rendering and verification:

```sh
go test -race ./...
go vet ./...
SDL_VIDEODRIVER=offscreen go run -tags legacysdl -race ./cmd/kitchen -capture artifacts/kitchen
SDL_VIDEODRIVER=offscreen go run -tags legacysdl -race ./cmd/behaviorlab -capture artifacts/behavior-lab
SDL_VIDEODRIVER=offscreen go run -tags legacysdl -race ./cmd/unified -capture artifacts/unified
```

The optional formal models need the TLA-ts CLI (`tla`) on PATH.

```sh
bash model/verify-controls.sh
bash model/verify-behavior-bridge.sh
bash model/verify-scene.sh
```

## Architecture

- **Signals**: typed state, lazy derivation, dynamic dependencies, batching, and scoped cleanup.
- **UI**: retained nodes, Tailwind-inspired utility subset, independently styled component slots.
- **Rendering**: SDL/OpenGL geometry, HarfBuzz shaping, reusable glyph and SVG masks; separate prototype for authoritative app state and renderer-owned motion.
- **Behavior**: headless keyed selection and focus, search, virtualization, tree operations, drag/move/resize, placement, motion/canvas, preferences, history and typed component semantics. Inspired by Vercel Labs [UI SDK](https://ui-sdk.dev/docs/core/behaviors), implemented in Go rather than porting browser code.
- **Agent**: opt-in in-process action registry with explicit policy, stale-ref rejection and sensitive-value redaction; no remotely exposed automation service.

## Status and documentation

- [Primitive kitchen sink and style API](README-kitchen.md)
- [Behavior suite and native integration](README-behaviors.md)
- [Documented behavior catalogue](behavior/catalogue.json)
- [Behavior-first roadmap](VOA-behaviors.md)

The current galleries exercise real native input and rendering, but not every
headless behavior is wired into a component. Full native accessibility,
IME/grapheme selection, physical GPU benchmarks, Windows/macOS backends,
general clipping and compositing, and production packaging remain work in
progress. The native C ABI declarations also need a production portability pass.

Voa uses the [MIT License](LICENSE). See [third-party notices](THIRD_PARTY_NOTICES.md) for dependencies and icons.
