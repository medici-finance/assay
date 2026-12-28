### Fixed
- The lane that merges reviewed Evidence pull requests works again where `main` restricts who can push. The staged workflow merges with an App that is on that list and on no ruleset bypass list, so GitHub still demands the approval and the required checks. It also runs on every push to `main`, merges one at a time and tries once more when another merge came first. It no longer arms GitHub's auto-merge, which could merge a later push without a security pass at it. It is not live until a maintainer promotes it; `tools/evidence-automerge/README.md` has the steps. (#1625, #1799, #4486)

### Added
- The same lane can merge the release App's version pull requests, only when the head is exactly the commit that a rebuild from the latest signed release gives and every required check succeeded. Off by default: the repository variable `AUTOMERGE_CATEGORIES` switches each kind on and off.
