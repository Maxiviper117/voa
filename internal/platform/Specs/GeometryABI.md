{"type":"test"}

# Shared production geometry ABI

The default byte-channel renderer uses native-compatible pointer-free Go
geometry records. The native view must preserve every field and the original
storage, with no transfer allocation. SDL3's opt-in normalized float variant
is separately compiled and exercised by the Go ABI test.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.GeometryABI | | | | |
| --- | --- | --- | --- | --- |
| fixture | exact? | no copy? | vertex bytes? | index bytes? |
| native | 1 | 1 | 20 | 4 |
