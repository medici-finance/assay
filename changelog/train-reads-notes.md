### Fixed
- `.assay-repin.yaml`: a rule that would change this file itself is refused when the rules are read, not only when a change is made.
- `desktrain follow` reads the reviews once more as the last thing before a pull request leaves its draft, so changes requested or an approval withdrawn meanwhile keep it a draft.
- The reader of the standing orders says `free: <item>` when nothing holds it, and the release train and the merging lane go on only after that line. Before, a reader that ended without an error and said nothing was enough.
- The setup of the merging lane says that its App must never have the right to write Environments.
