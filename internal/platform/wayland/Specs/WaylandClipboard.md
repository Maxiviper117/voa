{"type":"test"}

# Wayland data-device clipboard

A native cut may only change the editor after confirmed compositor ownership.
The C fixture uses real pipes and the production transfer logic, but injects
selection ownership notifications without a compositor. It covers stale
ownership markers, consumed input serials, timeouts, focus loss, bounded
partial reads, invalid UTF-8/NUL, immutable sends and a disappearing reader.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.WaylandClipboard | | | | | | | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | confirmed? | rejected? | stale ignored? | no gesture? | serial consumed? | focus cancelled? | timed out? | too large? | invalid utf8? | nul rejected? | partial read? | immutable send? | broken reader? | reads? | writes? | bytes? |
| native | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 4 | 16 |
