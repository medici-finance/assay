### Added
- Other operators can let reviewed records of checks merge by themselves, with their own Apps. They copy `tools/evidence-automerge/workflow-for-your-repository.yml`, which fetches the merge helper at a fixed commit, and name the Apps of the roles `verifier`, `reviewer` and `release` in `ASSAY_TRUSTED_BOT_SLUGS`. Nothing merges until that and the answer in `AUTOMERGE_CATEGORIES` are there. `docs/what-merges-without-you.md` has the steps. GitHub only.
- `writeguard` refuses an agent's command that would change the variable `ASSAY_TRUSTED_BOT_SLUGS`. This and its other rules for variables hold for those of an Environment too.

### Changed
- The merge helper takes the Apps from `ASSAY_TRUSTED_BOT_SLUGS` instead of fixed names and compares their account numbers too. A role that is missing, named twice or shared with another role stops it with an error that names the role. It also merges nothing where no ruleset of `main` requires an approval. Upgrade note: whoever runs a copy of the staged workflow or calls the helper passes `ASSAY_TRUSTED_BOT_SLUGS` and `MERGING_APP` to it, and adds the role `release` to that variable.
