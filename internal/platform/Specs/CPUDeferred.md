{"type":"test"}

# Deferred CPU presentation

Compositor-style backpressure is injected into the explicit native CPU memory
fixture. Static edits, a resize, and motion cannot be acknowledged or captured
while the target is busy. An unchanged retry after release must transfer the
entire latest raster, not just the last incremental damage.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.CPUDeferred | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | initial bytes? | deferred bytes? | catchup bytes? | resize bytes? | motion bytes? | deferred frames? | captures suppressed? | exact? | idle? | prior unchanged? |
| native | 480000 | 0 | 480000 | 563200 | 563200 | 6 | 6 | 1 | 1 | 1 |
