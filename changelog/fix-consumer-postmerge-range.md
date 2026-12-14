### Fixed

- After a merge, `statusgen verifyrun --fail-first --delivering-commit` supplies the delivery and its first parent to both runs. Consumer checks can use those commits even when the delivery has no brief trailer. Conflicting inputs or empty consumer pins now stop the check.
