{"type":"test"}

# Native clipboard payload and ownership contract

Headless native C fixture uses only synthetic local text, no real system clipboard.
Go UI tests cover cut acknowledgment, focus/caret/model staleness and action cancellation.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.NativeClipboard | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | no read? | unicode bytes? | fifo? | snapshot? | empty? | oversize? | nul? | max bytes? |
| native | 1 | 19000 | 130 | 1 | 1 | 0 | 0 | 1048576 |
