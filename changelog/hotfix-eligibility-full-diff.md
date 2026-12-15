### Fixed

- `cellctl hotfix install` decides eligibility from the complete diff between the pin's commit and the source, read in the install's own clone, instead of the forge's compare listing, which stops at 300 files. A source more than 300 files ahead of its pin can now be installed when every changed path is eligible; an ineligible path anywhere in the diff is still refused by name.
- `cellctl hotfix install --dry-run` now runs the same pin, source-rule and eligibility checks as the install (cloning as the invoking user, never building or installing), so a dry run no longer passes a source the install would refuse. Because it now clones, the dry run refuses to run as root: run it without `sudo` (a scripted `sudo cellctl hotfix install ... --dry-run` now exits 1).
