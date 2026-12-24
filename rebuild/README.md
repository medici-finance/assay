# rebuild

A second implementation of the 73 desk commands and `statusgen`, meant to behave identically to commit `1f11c00aa`
at a fraction of the size. **Nothing here is installed, released or called by anything.** The old build stays the only
one that acts until the owner switches.

- `cmd/<tool>/`: one small program per tool, same names as today, so permissions can still be given per tool.
- `internal/`: the shared code.
- `lab/`: the recorder and side-by-side comparer (a separate module; test tooling, reported separately).
- `ALLOWED.md`: the only differences tolerated. `ODDITIES.md`: old mistakes kept on purpose. `AGREED.md`: changes made to both sides.
- `BUILDING.md`: the rules every builder follows.

## Compare one command

    cd rebuild && GOWORK=off go build -o /tmp/new/ ./cmd/...
    cd rebuild/lab && GOWORK=off go build -o /tmp/tape ./tape
    /tmp/tape compare -old OLD_BIN_DIR -new /tmp/new CASES_DIR

`compare` needs root on Linux: each run gets a private mount namespace, so both builds see the same absolute paths and
every file they write is captured. Forge traffic is answered from the recording; a request that is not on it is a failure.
