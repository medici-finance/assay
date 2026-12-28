### Fixed
- The clone of the tracking repository that a cross-repository verifier works in now takes its `origin/main` from the source checkout's `origin/main`. It took the checkout's local `main`, so with an old local branch a run on landed work was noted as not landed, and with one that was ahead unlanded work could count as landed (#9823).
