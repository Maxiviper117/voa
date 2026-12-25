{"type":"test"}

# Portable native text input

UTF-16 native ranges are converted to exact UTF-8 editor boundaries. Explicit empty commits and relative native caret requests survive the wire. Invalid ranges and malformed transactions are rejected rather than truncated. This is a shared editor capability, not a claim of actual Cocoa or Android host integration.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.PortableIME | | | | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | preedit? | hidden? | surrogate rejected? | selection? | unit deletion? | scalar deletion? | replacement? | disjoint rejected? | range overflow? | cursor mode? | empty commit? | wire round trip? | corrupt wire? |
| native | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
