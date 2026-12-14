### Fixed
- `deskevidence` no longer dead-ends on a human-gated default branch: an Evidence row or outcome
  record aimed at `main` without `VERIFIER_MAIN_OK` (and with `--root`) lands on a side branch and
  opens a draft change under the verifier identity. `main` itself is still never written.
- On GitHub, a write that names a start branch now creates the missing branch first.
