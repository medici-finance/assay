### Fixed
- `statusgen verifyrun --open-bracket --git-history` now carries the flip-corpus tags (`refs/tags/corpus/flipcorpus/*`) and the objects they reach into the container's read-only git history, so the flip-corpus tests run inside the container bracket as they do on the host. No other ref is copied.
- The open fails closed on a malformed corpus tag: if any ref under `refs/tags/corpus/flipcorpus/` is symbolic, has an invalid name, or does not peel to a commit, `--open-bracket --git-history` refuses rather than skipping that tag.
