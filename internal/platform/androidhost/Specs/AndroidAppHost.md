{"type":"test"}

# AndroidAppHost

Production Android host and app actor exercised with a controlled native surface; this is not Android device execution.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.AndroidAppHost | | | | | | | | | | | | | | | | | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | suspended? | attach? | before present? | after present? | coalesced move? | logical ordered? | secondary release rejected? | exposure latched? | exposure waits? | exposure receipt? | exposure during post? | old ticket only? | new ticket waits? | new ticket receipt? | replacement? | old input rejected? | stale post rejected? | new epoch presented? | new touch? | resize cancels? | cancel before input? | overflow cancel? | drain pending? | destroy drained? | close? | closed rejects? |
| native | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
