### Fixed

- Check 1 of brief forge-neutral/49 can pass again on correct code. It expects the example brief to be offered, but the stream that `statusgen init` writes is parked, so the brief never was. The check now sets that stream to active first. What it asks is unchanged.
