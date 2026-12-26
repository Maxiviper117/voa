{"type":"test"}

# AndroidRegistration

Real registered typed actor and Voa CPU painter on a controlled Android host
surface. This is not device execution.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.AndroidRegistration | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | missing? | nil rejected? | registered? | lazy? | duplicate rejected? | first frame? | first changes? | one start? | fresh session? | factory failure? |
| native | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
