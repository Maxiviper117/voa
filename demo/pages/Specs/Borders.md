{"type":"test"}

# Rounded borders

The largest corner error is measured against a supersampled circular outline.
Center and ring errors are red-channel distances in byte values, measured on
a separate transparent overlay per backend.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.Borders | | | | |
| --- | --- | --- | --- | --- |
| backend | scale | worst corner? | center error? | ring error? |
| cpu | 100 | <=0.04 | <=2 | <=2 |
| cpu | 125 | <=0.04 | <=2 | <=2 |
| cpu | 150 | <=0.04 | <=2 | <=2 |
| cpu | 200 | <=0.04 | <=2 | <=2 |
| gpu | 100 | <=0.04 | <=2 | <=2 |
| gpu | 125 | <=0.04 | <=2 | <=2 |
| gpu | 150 | <=0.04 | <=2 | <=2 |
| gpu | 200 | <=0.04 | <=2 | <=2 |
