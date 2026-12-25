{"type":"test"}

# Native Vulkan retained frame slots

Measured actual headless Vulkan output against full replacement, including
nonoverlapping x/y changes, sentinel texels, a deferred frame and 20 warmed
pose changes. Each slot catches up independently. Staging counters count
actual host payload writes, not allocated capacity or GPU timing.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.NativeVulkanRetained | | | | | | |
| --- | --- | --- | --- | --- | --- | --- |
| fixture | atlas_delta? | warm_staging? | warm_geometry? | warm_frames? | validation? | exact_frames? |
| native | 4 | 0 | 0 | 20 | 0 | 25 |
