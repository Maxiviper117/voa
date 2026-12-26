{"type":"test"}

# Android native key admission

Controlled native callbacks exercise the production host's key mapping and FIFO; actual Android device execution is separate.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.AndroidKeyboard | | | | | | | | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | presentation gate? | navigation? | modifiers? | control space? | editor text? | single unicode event? | no dead or invalid? | ordered lanes? | f i f o? | shortcut? | stale generation? | retired connection? | space after focus? | space at delivery? | bounded f i f o? | lost drops keys? | touch cancel keeps keys? |
| native | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
