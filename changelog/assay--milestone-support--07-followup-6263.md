### Fixed

- The board can count a milestone as reached again. Work that waits for one starts once the milestone's own work is done, what it needs is reached and its exact version was accepted; an acceptance that is missing, revoked or superseded keeps the hold, and every other hold stays. The board takes the acceptances as values (`board.Options.Accepted`), and no command reads the receipts for it yet, so `statusgen --next-up` and `statusgen eligibility` still hold all work that waits for a milestone. The tests of this that the statusgen rebuild removed are back.
