### Fixed

- Check 1 of brief desk-supervision/37 has enough time to finish. It runs the tests of four package trees, and one of them can take longer than the ten minutes that both `go test` and `statusgen verifyrun` allow by default. It still runs the same packages and asks for the same result.
