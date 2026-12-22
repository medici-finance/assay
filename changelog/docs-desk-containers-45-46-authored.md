### Added
- Briefs `desk-containers/45` and `desk-containers/46` plan unattended cleanup of finished desk files: a closed maintenance class in the cell-operation contract with `cellctl gc` as its only member, then an hourly pass in every desk window with a staleness row in `cellctl check` (#5371). Nothing runs unattended until each brief's human decision is answered.
