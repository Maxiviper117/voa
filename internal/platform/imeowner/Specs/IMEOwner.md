{"type":"test"}

# Native owner synchronous IME shadow

A native owner can query nested, ordered changes synchronously without
changing the controlled model. Exact presented generation, revision, serial,
and candidate acknowledge a transaction. Stale or mismatched receipts never
replay unconfirmed edits. These shared owner checks do not claim a physical
Android device or Cocoa host.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.IMEOwner | | | | | | | | | | | | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | nested batch? | synchronous query? | no premature commit? | preserved mark? | queued behind receipt? | stale receipt? | exact receipt? | rejected receipt? | half surrogate? | scalar delete? | private query? | cropped range? | empty composition? | disjoint cocoa? | partial remark? | surrounding delete? | generation retired? | query boundaries? | blind receipt? | barrier before dispatch? | barrier without receipt? |
| native | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
