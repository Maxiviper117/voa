{"type":"test"}

# Native drop zone and payload contract

Isolated native C fixture, no system drag, no files opened. Higher-level Go tests
verify actor scope and generation checks, URI parsing and format validation.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.NativeDrop | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | outside? | occluded? | top? | serial? | files? | oversize? | retired? | text bytes? |
| native | 0 | 0 | 2 | 2 | 2 | 0 | 0 | 900 |
