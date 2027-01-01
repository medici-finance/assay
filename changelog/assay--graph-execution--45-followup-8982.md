### Fixed
- `statusgen --eligibility --json` again says of a handoff receipt what the landing commit stood on, which pull request delivered it, which record holds the contract result, which version of the producer's brief it is for and which head of main it was worked out against. It names the landing commit on the default branch, also where an older record names the head of the merged branch.
- A handoff that nobody can judge without the forge is `receipt-unavailable-offline` again, the reason that `deskboard` looks for when it says what to do next.
- "Waiting on a delivery" on the board again lists the consumers that can start, with the receipt and the commit to start from, next to those that still wait.
- Each handoff again says what to do next, in the `next` field of `statusgen --eligibility --json` and `--next-up` and on the board. `deskdispatch` and `deskboard` print it, and it was empty.
