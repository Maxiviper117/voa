{"type":"test"}

# Wayland GPU configuration gate

The native C fixture checks configure, physical extent, suspension, scale and
cached geometry staging for a subsequent Vulkan WSI commit. It cannot
manufacture a compositor surface. Actual Vulkan rendering is independently
tested in the genuine headless Vulkan suite; actual Wayland WSI still needs a
real compositor and qualifying driver.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.WaylandGPUGeometry | | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | preconfigure? | configured? | resize deferred? | fractional? | suspended? | restored? | no fake handles? | width? | height? | scale120? | geometry stages? |
| native | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 150 | 113 | 150 | 3 |
