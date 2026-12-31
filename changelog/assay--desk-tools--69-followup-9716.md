### Fixed

- Check 4 of brief desk-tools/69 gets 30 minutes instead of the default 10, and its `go test` gets 25 minutes for each package instead of 15. On a busy machine the tests of one package need about 19 minutes, so a run stopped without an answer or failed although every test passes. What the check asks is unchanged.
