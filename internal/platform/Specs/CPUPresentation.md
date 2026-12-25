{"type":"test"}

# CPU framebuffer presentation contract

This page measures the real Voa own CPU rasterizer through a deterministic
in-process surface target. The target's readback is compared against every
rendered RGB pixel. This proves the presenter contract and SDL-resource
separation, not native desktop/driver behavior. Use CPUDesktop for the latter.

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
| test-memory | 480000 | <480000 | 480000 | 691200 | 1 | 1 | 1 |
