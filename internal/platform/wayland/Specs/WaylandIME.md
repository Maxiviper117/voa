{"type":"test"}

# Native Wayland text-input-v3

Inject protocol callbacks into the actual native seat owner and drain its FIFO. These checks measure lifecycle, batching, serial mapping, actor barriers, privacy, bounded history, fallback XKB, and Unicode payloads. They do not assert physical input-method interoperability.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.WaylandIME | | | | | | | | | | | | | | | | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | before enter? | atomic? | private default? | actor barrier? | same serial? | same generation mismatch? | deferred state? | matching done? | retired generation? | offered context? | invalid delete? | leave clears? | reenter? | long payload? | bounded history? | unconsumed keys? | repeated state? | queued barrier? | invalid context? | oversize? | enables? | disables? | commits? | batches? | rejected? |
| native | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 4 | 3 | 80 | 12 | 7 |
