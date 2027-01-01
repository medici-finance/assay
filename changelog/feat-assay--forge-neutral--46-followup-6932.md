### Changed
- The forge mirror Store conformance suite now tests its two completeness guards separately: a partial update that advances `LastComplete`, and complete coverage published without a complete scan. The planted fault for them is split in two, so removing either guard alone fails the suite.
