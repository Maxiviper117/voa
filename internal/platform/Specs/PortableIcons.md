{"type":"test"}

# Portable icon coverage

Compare every bundled outline icon at seven physical sizes with the actual desktop librsvg/Cairo mask. Bound normalized full-image error and absolute error relative to reference ink, not merely shape extent.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.PortableIcons | | | |
| --- | --- | --- | --- |
| fixture | cases? | mean error? | ink error? |
| native | 35 | 1 | 1 |
