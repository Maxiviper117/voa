{"type":"test"}

# Android native CPU surface owner

A host fixture measures the shared Android surface lifecycle, epoch and
CPU damage contract, including a blocked simulated native post and required
drain barrier. It does not claim real Android device execution. The separate
genuine NDK NativeActivity probe validates actual Android cross-linkage.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.AndroidSurface | | | | | | | | | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | first full? | idle skip? | partial damage? | expanded damage? | invalid damage? | deferred recovery? | same size epoch? | stale attach consumed? | stale frame rejected? | resize while blocked? | lease survives? | stale post not published? | old destroy safe? | destroy drains? | previous resize drains? | closed rejects? | density validated? | exact pixels? |
| native | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
