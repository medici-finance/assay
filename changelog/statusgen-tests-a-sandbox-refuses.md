### Changed
- `statusgen verifyrun` records a check as unknown, not as failed, when every Go test that failed in it needs something that its sandbox does not give: a sandbox of its own, a file given to another user, or a root folder that is known to belong to root. One test that failed for another reason keeps the check failed.
