# Native Vulkan rendering

Build tag `nativevulkan` enables Voa's native Vulkan backend. The loader is
resolved at runtime, not linked as a mandatory runtime dependency. It requires
Vulkan 1.1, presentation fences (EXT swapchain maintenance 1, including surface
maintenance), mutable swapchain image formats, and a graphics/present queue.
Native window support is Win32 and XCB; real GPU policy accepts qualified
discrete/integrated devices, not CPU software drivers. Explicit headless tests
may use Mesa lavapipe.

The device owner uses two frame slots. Acquire, submit and present fences are
checked independently; a graphics fence alone cannot release an acquire fence,
presentation semaphore or swapchain. Resize polls pending work instead of
waiting for device idle in the frame path. No prepared hit geometry moves
forward on deferred presentation. Each slot retains its own R8 coverage atlas
and catches up only missing rectangles from a bounded revision journal. An
unknown or expired slot revision triggers full replacement; overlapping dirty
rectangles coalesce. Stable vertices are retained per slot, and ordinary layer
poses use push constants. Fractional transformed rounded coverage is rerasterized
into a separate transient buffer rather than stretching old samples. GPU triangles
and atlas sampling render directly into a linear-light sRGB attachment, even
when the native swapchain reports only a compatible UNORM image. Capture
copies the actual GPU image before presentation only when requested.

Shader rebuild (requires glslangValidator, spirv-val and Python 3):

```sh
python internal/platform/vulkan/build_shaders.py
```

Verification:

```sh
VOA_VULKAN_HEADLESS=1 go test -tags nativevulkan -count=1 -v ./internal/platform/vulkan ./app -run 'TestHeadless|TestVulkanTypedScene'
bash model/verify-native-vulkan-wsi.sh
bash model/verify-native-vulkan-retained.sh
python tools/acceptance/run.py NativeVulkanRetained
python tools/acceptance/run.py NativeVulkanRetained --negative-control
python tools/acceptance/run.py NativeVulkanWSI
python tools/acceptance/run.py NativeVulkanWSI --negative-control
```

The headless gate requires an ICD exposing VK_EXT_headless_surface and the
Khronos validation layer. Headless software GPU testing is not desktop or
physical GPU performance acceptance. The existing Voa geometry and shaped
glyph coverage are consumed by this backend. Static vertices currently use
host-visible coherent buffers, with one resident copy per slot. Physical GPU
residency/bandwidth measurements and device-local placement are follow-up work.
Host staging counters count payload bytes, not reserved memory or scanout. To
compare CPU-expanded and retained software Vulkan paths without capture, run
`VOA_VULKAN_HEADLESS=1 go test -tags nativevulkan -run "^$" -bench BenchmarkNativeVulkanRetained -benchtime=40x ./internal/platform`.
