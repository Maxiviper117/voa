{"type":"test"}

# Native window host contract

The native host fixture runs the actual C queue and wake primitive alongside
Voa's owned rasterizer and the native callback guard. It verifies ordered
delivery, live-size rendering, hidden/restore handling and closure. It does
not establish that the X11 or Win32 OS message adapters work on a desktop.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.WindowHost | | | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | frames? | ordered events? | wake events? | depth? | same thread? | pixel exact? | warm glyphs? | no sdl? | suspended? | close first? | safe stop? |
| native | 20 | 7 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
