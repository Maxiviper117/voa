{"type":"test"}

# Android native InputConnection host

Controlled native host measures connection tokens, ordered UTF-16 batches, presentation and rejected receipt barriers; not Android device execution.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.AndroidIME | | | | | | | | | | | | | | | | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | before present? | opened? | nested? | marked? | shadow? | inner end? | outer end? | batch dispatched? | queued? | receipt preserves shadow? | second dispatched? | rejected retires? | ordered touch? | stale focus blocked? | focus lost? | replacement? | surrogate reject? | codepoint delete? | detached reject? | private undisclosed? | exposure queues? | exposure delivers? | same surface resize? | resize while editing? | resize receipt? |
| native | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
