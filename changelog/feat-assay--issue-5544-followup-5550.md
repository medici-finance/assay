### Added
- Design record `DR-delivery-anchor` (proposed, unratified) and brief desktools-v2/84: a cross-repository verifier receipt will bind the delivering change's forge-recorded merge commit, and post-merge fail-first runs and the closure gate will take that commit's first parent as the base, refusing when the anchor is absent or unresolvable (#5544).
