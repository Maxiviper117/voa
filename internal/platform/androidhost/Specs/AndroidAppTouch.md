{"type":"test"}

# AndroidAppTouch

Production Android host and app actor exercised with a controlled native surface; this is not Android device execution.

```agnesse
define COMMAND_PATTERN
python artifacts/agnesse/slim.py
```

| Import |
| --- |
| tools/acceptance |

| decision:voa_fixture.AndroidAppTouch | | | | | | | | | | | | | | | |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| fixture | switch? | slider? | reset volume? | count? | pixels? | ime commit? | ime pixels? | failed cut? | confirmed cut? | unicode paste? | physical keys? | limited i m e? | dead key? | limited delete? | icon pixels? |
| native | 1 | 1 | 40 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 | 1 |
