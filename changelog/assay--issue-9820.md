### Fixed
- `deskdispatch` can again dispatch a brief that records its human's ruling: it now gives `statusgen` the brief's id, `<stream>/<NN>`, where it gave a path that `statusgen` refuses. A ruling made for another brief is still refused, and so, before the claim, is a brief whose id is not its own; that id is now checked more strictly. (#9820)
- A verifier dispatch refused before its attestation no longer leaves its new worktree behind, which stopped the next try with `target already exists`. (#9820)
