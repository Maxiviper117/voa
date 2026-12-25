{"type":"test"}

# Native IME composition

The CPU fixture presents actual composition pixels without changing the model
label. Candidate geometry, composition underline, hidden cursor, privacy and
clear-to-identical-pixels are measured on the same scene.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.IMEComposition | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | visible? | semantic unchanged? | candidate moved? | underline? | private by default? | explicit surrounding? | hidden cursor? | clear restores? | scene valid? | changed pixels? |
| native | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | >0 |
