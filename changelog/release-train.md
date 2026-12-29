### Added
- **The release train.** A release now starts by itself when changes that ship are waiting: a repair
  after two quiet hours, everything else within a week, one a day at most, and never while a standing
  order holds the release. A person still approves every release, and is asked only after the smoke test
  passed for exactly that commit, unless a person started it with `without_smoke_test`. After the approval
  the orders are asked once more, before anything is published. The new tool
  `desktrain` then opens the pull requests that pin the release, made from the signed release and a small rules file (`.assay-repin.yaml`), and proves right before
  the merge that nothing else is in them. It stands still until a maintainer has activated the staged
  workflows and set `ASSAY_RELEASE_TRAIN` to `on`.
### Changed
- A release that a program started names the person who approved it as its authorizer.
- The staged release-by-merge lane is dropped: the release train starts releases, and a person approves
  each one.
