### Added

- `verifyctl import` converts the rows of a brief's Verify table into check files that the in-cluster controller can run. A brief that states its checks in its front matter has those converted instead. It converts only a row whose command and whole Expect cell it can read, and lists every other row with the reason. A check records a digest of the row it came from. Checks gain fixtures and the matchers `contains`, `absent`, `number`, `digest`, `jsonpath` and `compare_to`.
