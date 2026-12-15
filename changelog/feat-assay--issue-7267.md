### Fixed

- `statusgen --lint --diff-base <ref> --acceptance-forge` now reads recorded acceptance-transition approvals. Before, `--acceptance-forge` was not passed to the two inner lint runs, so every acceptance transition was reported as `could-not-check human authority: --acceptance-forge is required` even with the flag given. The differential form now gives the same verdict as the whole-tree `--lint --acceptance-forge`. Without the flag it still refuses as before, and a transition with no recorded human approval still fails.
