{"type":"test"}

# Native IME result admission

This native C fixture exercises the bounded composition result queue. It
does not claim actual Win32 IMM or XIM traffic. Actor tests verify control
identity, typed writes, renderer geometry and sequential exact results.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.NativeIME | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | unfocused? | retired? | canceled? | oversize? | duplicate? | results? | bytes? | blurred? |
| native | 0 | 0 | 0 | 0 | 0 | 2 | 1400 | 0 |
