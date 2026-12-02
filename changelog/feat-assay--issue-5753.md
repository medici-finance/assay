### Fixed
- `deskevidence` refuses a landing on a branch that already backs a merged change, or a closed one with no open change beside it, so a second Evidence landing on one brief on the same day can no longer reuse a finished change's branch. The verify-desk skill now asks for a per-pass branch suffix (date plus time of day).
