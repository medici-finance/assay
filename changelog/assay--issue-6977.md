### Changed
- desk-tools/48's Verify row 4 now checks deskkit's `TestReadMetersAgreesWithGate`, so the row fails without the delivery. That test compares the read-only budget meters with the enforcing gate for every budget tier, one write below the limit and at it. The old row ran a statusgen test that passed with or without the delivery. The brief's Verify table moves to `version: 4`.
