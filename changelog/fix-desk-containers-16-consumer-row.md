### Fixed

- `desk-containers/16` check 6a no longer claims the delivered consumer routing is all true. It asserts the one claim the delivery contradicts, checks the corrected routing for the `the-desk` skill body, and can still fail. The brief moves to version 3; a person has to approve the changed check before the brief can close (#8137).
