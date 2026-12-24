{"type":"test"}

# Native CPU desktop framebuffer

Run on an unobscured X11/Win32 desktop. Actual native framebuffer readback
must match the Voa canvas; the SDL renderer and both SDL textures must be
absent. A missing native backend fails the run rather than passing via SDL.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.CPUPresentation | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- |
| expected backend | full bytes? | edit bytes? | expose bytes? | resize bytes? | pixel exact? | idle skipped? | no sdl resources? |
| desktop | 480000 | <480000 | 480000 | 691200 | 1 | 1 | 1 |
