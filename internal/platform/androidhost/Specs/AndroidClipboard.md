{"type":"test"}

# Android clipboard request and receipt

Native OS clipboard owner is controlled in this host test; actual device execution is separate.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.AndroidClipboard | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | ordered admission? | native take? | exact i d? | write receipt? | unicode paste? | stale cut? | invalid u t f8? |
| native | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
