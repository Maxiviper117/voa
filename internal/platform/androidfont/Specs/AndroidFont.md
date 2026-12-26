{"type":"test"}

# Android native font wire and retained compositor

A deterministic native-provider payload fixture exercises the production
UTF-16/UTF-8 wire decoder, phase/face cache and real Go ownraster retained
canvas. It does **not** substitute for on-device TextShaper or glyph raster
acceptance. The genuine JNI/NDK font probe is separately built and signed.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.AndroidFont | | | | | | | | | | | | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | utf16? | boundaries? | bidi? | faces? | surrogate rejected? | nan rejected? | truncated rejected? | oversize rejected? | packing? | stride rejected? | same desktop mask? | cache hit? | face isolation? | phase isolation? | size isolation? | failure rejected? | retry? | clipped pixels? | idle? | eviction bound? | retained pixels? |
| native | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
