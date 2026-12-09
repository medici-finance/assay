### Changed

- The Kubernetes desk briefs now specify how to qualify a worker repair, independent review and the first downstream test against a merged delivery.
- A new brief, graph-execution/44, specifies how a producer names one consumer that can start from a receipt for the landed delivery, and how the board shows that receipt or the exact hold and its owner.
- graph-execution/25 now states who may mark an enrolled PR ready: the worker, at the read-only controller's request, after rechecking enrollment, independent approval of the current head against the recorded base, and required CI for that head. The act goes through the existing ready gate with its current preconditions. Missing or stale evidence keeps the PR in draft with the reason on the board.
