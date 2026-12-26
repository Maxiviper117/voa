{"type":"test"}

# Native color glyphs, retained pixels and cache identity

Controlled native font payload through real CPUScene, not Android device execution.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.AndroidColorGlyph | | | | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | color wire? | non premul? | bounded? | truncated? | color face? | invalid face? | mixed run? | tint isolation? | plain key? | scene? | intrinsic? | idle? | eviction? |
| native | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
