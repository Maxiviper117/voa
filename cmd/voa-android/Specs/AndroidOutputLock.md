{"type":"test"}

# AndroidOutputLock

Actual Linux file lock, canonical directory and all Android build entry points.
No SDK is needed for the contested-output test because the contenders must
reject before reaching any tool. The separate external APK integration
fixture verifies real signing and failed-build preservation.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.AndroidOutputLock | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | owner? | external? | app? | font? | surface? | prior? | distinct? | exit? |
| native | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
