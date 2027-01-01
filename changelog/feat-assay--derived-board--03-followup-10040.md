### Fixed
- `statusgen reconcile` no longer moves a brief to `implemented` for a merge that was taken back before it was on record. The delivery is recorded, and the brief is held with the reason `receipt-stale`, or `delivery-unknown` where nobody can tell whether the merge still stands.
- Where a brief has several merges that each finish the work, `statusgen reconcile` goes by the newest one and names it as the witness, as the briefs that build on it do.
- A revert no longer counts once it was itself reverted by a commit that puts all of the work back, nor when its message says that it takes a merge back but it leaves a file of that work in place. The message of a commit alone never clears a revert.
- A brief with `blocked-by: env` shows as `blocked` instead of `todo` or `in-progress`: in a README table written from records, in `statusgen brief --json` and in `statusgen launch`. What is on record stays as it was.
