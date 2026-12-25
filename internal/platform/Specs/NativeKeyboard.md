{"type":"test"}

# Native keyboard translation

This fixture uses the actual XKB keyboard layout/Compose engine, native host
FIFO and event translation without an X server. It is not a desktop input
test. The separate Go UTF-16 fixture exercises the Win32 decoder.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.NativeKeyboard | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | portuguese? | acute? | caps? | focus reset? | layout reset? | alt gr? | shortcut text? | shift tab? | keypad? | repeat? | group? |
| xkb | ação | é | Aa | e | a | € | 0 | 1 | 1 | 1 | ф |
