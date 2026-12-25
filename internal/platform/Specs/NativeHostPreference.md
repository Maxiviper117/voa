{"type":"test"}

# Native window host preference

These measured selector checks exercise Wayland session hints, strict host choices and native/legacy fallback restrictions. A separate fixture rejects Vulkan qualification and proves same-owner CPU startup; a real compositor test verifies actual selection.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.NativeHostPreference | | | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | session? | display? | inherited socket? | explicit x11? | no wayland build? | legacy sdl? | empty hints? | native x11 fallback? | legacy auto fallback? | no gpu to cpu? | strict native? | priority native? |
| native | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
