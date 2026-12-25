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
and updates it only when the immutable atlas revision changes. GPU triangles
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
python tools/acceptance/run.py NativeVulkanWSI
python tools/acceptance/run.py NativeVulkanWSI --negative-control
```

The headless gate requires an ICD exposing VK_EXT_headless_surface and the
Khronos validation layer. Headless software GPU testing is not desktop or
physical GPU performance acceptance. The existing Voa geometry and shaped
glyph coverage are consumed by this backend; animation geometry is still
expanded on the CPU, and each frame slot receives a full R8 atlas on a revision
change. Retained GPU geometry, incremental uploads and hardware measurements
are follow-up optimization work before complete SDL retirement.
