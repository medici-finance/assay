### Fixed
- `deskclose triage --disposition human-decided` now closes an ask whose numbered options open with `(a)`/`(b)` labels under a bold `**Options**` label, when the reply is the bare lower-case letter the ask requested (`a`). The record reads the label as the option id, and the inbox screen reads the same ruling as already ruled. A lower-case letter counts only as the whole reply.
