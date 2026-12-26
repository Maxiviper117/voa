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

Full Android app integration is a later slice: this package cross-compiles
for Android and Darwin and is already used by the desktop production atlas,
not a substitute renderer. Android's native glyph provider from the previous
slice and native surface still need to be wired into the common application
and presentation owner.
