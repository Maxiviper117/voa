{"type":"test"}

# Portable production CPU scene

Actual desktop Cairo/Pango/SVG masks feed both the production desktop atlas
and the portable CPU scene. Both use shared coverage, vertices and retained
CPU frame encoder. Compare every pixel after static, fractional, integer
motion and repeated idle presentations at normal, fractional and restored
density. Verify editor preedit never mutates committed state.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.PortableCPUScene | | | | | |
| --- | --- | --- | --- | --- | --- |
| fixture | exact frames? | changed frames? | idle frames? | dpi? | semantic? |
| native | 12 | 9 | 3 | 3 | 1 |
