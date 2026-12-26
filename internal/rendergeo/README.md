# Shared scene geometry

Production scene geometry no longer stores C-backed vertices. Go vertices
and signed 32-bit indices are pointer-free records. The ordinary CPU/native
Vulkan build uses 20-byte byte-channel vertices; optional SDL3 selects its
32-byte normalized-float ABI at compile time (nativeonly overrides that
legacy tag). The native upload bridge proves size, alignment, all field
offsets, and full-channel constant against the actual C headers before
borrowing a slice's storage. No per-frame conversion buffer or pointer
retention is introduced.

```text
arranged scene.Node
  -> BaseShapes / EditorShapes (common paint order and geometry)
  -> CoverageCache (ownraster rounded coverage, clipping, phase cache)
  -> typed Vertex / Index (native desktop, legacy SDL/Blend2D, Vulkan)
  -> retained ownraster / native GPU presentation
```

The shape recipes are independent of native font and window APIs. Editor
shape coordinates use the active font provider's exact caret positions;
selection and native IME preedit remain purely visual. The rounded coverage
cache is paint-independent, bounded, and origin-relative to preserve phase
reuse, while fractional transforms are re-integrated. Coverage batches borrow
scratch storage until the next cache call; retained frames must own their
immutable shape/mask records. The aligned rectangle path uses one embedded
coverage record rather than allocating.

CPUFrame is the actual desktop quad decoder and owner of immutable mask refs,
frozen static display lists and per-layer moving geometry. CPUScene arranges
the same scene.Node tree using shared logical-to-physical scaling, a native
font-only provider, shared ShapeEncoder, and the same retained CPUFrame.
The native Android SurfaceView probe uses this scene compiler; a desktop
Cairo/Pango/SVG adapter test compares entire presented framebuffers at
1x/1.5x/restored scale with motion, clip, preedit and idle damage. Native
glyph/texture coverage must remain immutable for prepared and frozen lists.
Partial preparation or invalid motion never publishes a new frame.

The remaining Android integration is a production app.Program host with the
existing actor, typed actions, ordered input/IME and presented frame receipt.
Device execution and native SVG/color/custom font support are separate gates.
