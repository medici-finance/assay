### Fixed
- `statusgen reconcile` no longer moves a brief to `implemented` for a merge that was taken back before it was on record. The delivery is recorded, and the brief is held with the reason `receipt-stale`, or `delivery-unknown` where nobody can tell whether the merge still stands.
- A brief with `blocked-by: env` shows as `blocked` instead of `todo` or `in-progress`: in a README table written from records, in `statusgen brief --json` and in `statusgen launch`. What is on record stays as it was.
