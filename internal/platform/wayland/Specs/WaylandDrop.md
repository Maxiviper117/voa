{"type":"test"}

# Wayland native receive-only drop

The fixture exercises the actual native slot policies, bounded pipe reader
and exact actor receipt with injected Wayland drag events. It verifies COPY
only, topmost generation, no pre-drop data, remote URI rejection, stale
receipt/queue expiry and hidden-surface rejection. No physical compositor
drag is claimed.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.WaylandDrop | | | | | | | | | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | files? | text bytes? | finished? | topmost? | no before drop? | partial read? | leave after drop? | stale receipt? | duplicate receipt? | retired zone? | remote uri? | no move? | oversize? | timeout? | suspended? | queued expiry? | no fallthrough? | stale revision? |
| native | 2 | 6 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
