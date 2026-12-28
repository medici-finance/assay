### Added
- One question at set-up: "What may be merged without you?" The operator answers nothing, records of checks and version pins, or also low-risk changes, in the repository variable `AUTOMERGE_CATEGORIES`, and can change it at any time. The merge helper reads it again right before each merge and prints the answer that it followed. `docs/what-merges-without-you.md` has the choices and the one definition of "low-risk". No tool in this release merges low-risk changes; that needs the fleet.
- `writeguard` refuses an agent's command that would change the answer.

### Changed
- The staged workflow that merges Evidence pull requests merges **nothing** until the operator allows it. Before, an unset `AUTOMERGE_CATEGORIES` meant `evidence`. Upgrade note: whoever already runs a copy of this workflow sets the variable and gives the App that merges the right to read Variables, or nothing merges any more.
