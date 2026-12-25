{"type":"test"}

# Wayland native seat input

Exercise the actual C FIFO, contact ownership, wheel-frame handling, XKB
mapping and composition, repeat logic, and cursor shape admission. The
fixture injects protocol-equivalent events without a live physical seat.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.WaylandSeat | | | | | | | | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | pointer events? | coalesced motions? | cancelled? | key events? | text events? | repeats? | long text bytes? | wheel? | fractional wheel? | compose? | shortcut? | alt gr? | focus stops repeat? | fifo? | cursor? | touch cancel no frame? | touch id reused? |
| native | 6 | 1 | 2 | 4 | 4 | 2 | 63 | 48 | 12 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
