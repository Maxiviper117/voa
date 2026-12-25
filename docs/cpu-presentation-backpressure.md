# Nonblocking CPU presentation

A synchronous DIB or MIT-SHM transfer copies every submitted source row before
returning. Wayland and other compositor-owned buffers introduce a second
lifetime: an in-flight native buffer cannot be written until released. Keep that
lifetime in the presenter, not in the Voa retained canvas.

```mermaid
flowchart LR
  Actor --> Scene[Latest scene]
  Scene --> Raster[Retained CPU raster]
  Raster --> Transfer{Target available?}
  Transfer -->|yes| Commit[Copy and commit]
  Transfer -->|no| Deferred[Defer without publication]
  Deferred --> Wait[Pump events and pace retry]
  Wait --> Scene
  Commit --> Published[Publish presented hit geometry]
```

The CPU presentation boundary now supports a nonblocking refusal. No pixels are
transferred when busy. The caller receives `AtlasStats.Deferred` (not a device
error), the displayed hit geometry stays at the last successful frame, and a
requested capture is not written. A deferred attempt invalidates the damage
base because the raster may already have consumed its dirty tiles. On the next
successful attempt the current framebuffer is transferred in full. After this
catch-up, incremental updates and idle skipping resume. No old frame is replayed.

The owner event pump is not reentered during an interactive frame. Scripted
captures explicitly pump native completion events between bounded retries,
without arming a live-frame callback or consuming queued input.

TLA-ts explores the abstract dirty/acknowledged-frame contract, with three
injected faults (false acknowledgement, retaining a stale damage base, and
capturing a deferred frame). Go and AgNesse measure the production CPU
rasterizer with a deliberately blocked memory fixture including multiple
edits, a resize and changing motion transforms. The fixture tests support
future compositor adapters but do not establish actual Wayland behavior.

```sh
go test ./internal/platform ./internal/render -run '^TestCPUDeferred' -v
bash model/verify-cpu-deferred.sh
python tools/acceptance/run.py CPUDeferred
python tools/acceptance/run.py CPUDeferred --negative-control
```
