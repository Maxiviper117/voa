{"type":"test"}

# Wayland shared-memory buffer ownership

The Go test calls the same C configure/scale, buffer selection/catchup, wake and
release code as the real XDG shell adapter, but uses explicitly constructed
memory buffers with injected compositor events. It must not overwrite a busy
slot, must copy stale slot damage on release, and must resize at fractional
scale. This is not live compositor acceptance.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.WaylandBuffers | | | | | | | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | initial? | first slot? | second slot? | third slot? | deferred? | catchup? | resize? | fractional? | commits? | releases? | max busy? | preconfigure rejected? | exact? | wake? | suspension? | no busy overwrite? |
| native | 4800 | 4800 | 4800 | 400 | 0 | 100 | 7000 | 11000 | 7 | 5 | 3 | 1 | 1 | 1 | 1 | 1 |
