### Changed
- `statusgen`: a person who accepts that nobody but its author verified a brief says why: `approve <brief> own-brief <digest> because <reason>`. The change to `verified` keeps the person and the reason, and the board, the lint (`gate-own-brief-alone`) and `verifyclosure` show that a person accepted it, and why.
- `statusgen`: a run by somebody else than the author goes on counting when the author runs the checks again after it.
- `statusgen`: where the page of a brief came in with an address that names no account, the lint says that the author cannot be told from the verifier (`gate-own-brief-unread`).
- `statusgen`: such an earlier run counts when it has a record of its own, its check still reads the same, the forge said who made its record, and no run by anybody ended that check in anything but a pass since. Where the forge gave no answer, the refusal says so.
