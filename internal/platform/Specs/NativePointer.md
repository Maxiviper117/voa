{"type":"test"}

# Native pointer ownership

The shared C pointer normalizer and FIFO run without OS desktop access.
The Go UI tests separately exercise the viewport's real drag controller.
OS-delivered contact, capture, cursor and touch event acceptance are still
required on a desktop.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.NativePointer | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | normal release? | cancel? | stale release? | identity? | no promotion? | focus cancel? | cursors? | fresh contact? |
| native | 1 | 1 | 0 | 1 | 1 | 2 | 12 | 1 |
