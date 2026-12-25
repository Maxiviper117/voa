{"type":"test"}

# Native Vulkan WSI and solid GPU rendering

Fresh headless Vulkan graphics-pipeline output, copied from the actual
swapchain image before present. The blend canary distinguishes linear-light
compositing on the sRGB view from blending encoded sRGB bytes. Headless
presentation does not establish physical GPU or desktop window acceptance.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.NativeVulkanWSI | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | submitted? | presented? | generations? | extent? | validation? | red? | blue? | clip? | blend? | green? |
| native | 202 | 202 | 11 | 192x144 | 0 | 255 | 255 | 255 | 1 | 255 |
