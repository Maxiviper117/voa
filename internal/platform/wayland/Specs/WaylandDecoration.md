{"type":"test"}

# Native Wayland client-side window decoration

Real decoration pixel buffers on the native fixture, bounded frame slots, geometry transitions and controller input. The independent genuine headless Vulkan test verifies late staging at WSI. Actual child surfaces, compositor gestures, and physical output remain desktop gates.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.WaylandDecoration | | | | | | | | | | | | | | | | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | client geometry? | fractional? | pixels? | main independent? | reserved before commit? | backpressure? | latest catchup? | maximize? | fullscreen? | server side? | move? | resize? | menu? | release qualified? | cancelled touch? | no gesture? | no fallthrough? | close? | double click? | tiny geometry? | reservations? | stages? | commits? | releases? | actions? |
| native | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 10 | 10 | 10 | 25 | 7 |
