### Changed
- `statusgen`: a person who accepts that nobody but its author verified a brief says why: `approve <brief> own-brief <digest> because <reason>`. The change to `verified` keeps the person and the reason, and the board, the lint (`gate-own-brief-alone`) and `verifyclosure` show them.
- `statusgen`: a run by somebody else than the author goes on counting when the author runs the checks again after it.
- `statusgen`: where the page of a brief came in with an address that names no account, the lint says that the author cannot be told from the verifier (`gate-own-brief-unread`).
