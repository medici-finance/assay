### Fixed
- `deskevidence --outcome-record` now refuses a failed or blocked verify-outcome record whose `row_results` carry a non-pass row but whose `rows` held set is empty or omitted, naming the non-pass row identities to copy in, so a blocker no longer reads as holding the whole brief. Records already landed are unchanged.
