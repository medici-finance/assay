### Fixed
- `deskboard prs`, `deskflip` and `deskpost ready` no longer print a `--stamp-only` fix line for an attested change whose branch is not its attestation record's branch (a re-cut). They print the refusal `--stamp-only` would give instead. `deskkit.StampOnlyFix` is now the only producer of that line, and it runs the same branch check.

### Changed
- The deskdispatch reference now states that a re-cut attested change must be dispatched fresh with `--attest-worker`, and explains why no verb re-attests an open change.
