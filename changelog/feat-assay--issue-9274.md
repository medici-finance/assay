### Fixed
- `muhar` no longer discards a sweep as `HARNESS BROKEN` when the source tree is read-only. If a file the spec mutates cannot be written in place, the sweep runs in a temporary copy of the tree and gives the same verdicts a writable tree gives. Writable trees are swept exactly as before.
