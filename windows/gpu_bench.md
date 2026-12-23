# Windows GPU presentation experiment

Use a configured SDL3 Go environment with the packaged DLLs on PATH.
The Python script writes a Go overlay to a scratch directory. Only the
instrumented executables use it. Use the original scripted Motion Lab scene,
without gallery mode or the optional renderer selection flags. Run one
process at a time, keeping the monitor, resolution and driver fixed.

```powershell
$b = "$env:TEMP/voa-gpu-bench"
python -X utf8 windows/gpu_bench.py $b
go build -tags=sdl3gpu -overlay "$b/overlay.json" -o "$b/" ./cmd/motionlab ./cmd/unified ./cmd/isolation
$env:SDL_GPU_DRIVER = "direct3d12" # or vulkan
$env:VOA_FLIGHT = "1" # 1, 2 or 3
$env:VOA_SYNC = "0" # 0 or 1
$env:VOA_PREWAIT = "0"
$env:VOA_OFFSCREEN = "0"
& "$b/motionlab.exe" -no-frame-capture -capture "$b/results"
```

Check stderr for the adapter, driver, supported swapchain modes and requested
versus reported VSync. Check exit status before comparing reports. Use unique
result directories. Compare three trials per combination, rotating queue depth.
Keep the same simulation rate and warmup. No extra pacing is added.

- Times are milliseconds. Submission measures the motion command buffer call.
  Nonpresent includes submission and other draw work outside SDL_RenderPresent.
  CPU time is aggregate process kernel plus user time over the timed loop.
- Gap measures intervals between draw returns. Return rate is application
  throughput, not physical scanout. VSync readback cannot establish scanout.
- Set VOA_PREWAIT=1 separately to time SDL_WaitForGPUSwapchain before present.
  That interval counts toward nonpresent. Leave it disabled for normal trials.
- Set VOA_OFFSCREEN=1 only for capture-free Motion Lab. The motion pass renders
  into the usual target. Each command buffer signals a fence and the CPU waits
  before continuing. Completed time includes submission, GPU work, scheduling
  and fence wakeup. This excludes SDL's final texture copy and presentation.
  It is not an isolated shader timestamp. Never use this mode for screenshots,
  stress tests or interactive work.
